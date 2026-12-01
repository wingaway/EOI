package pg

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"eoi/internal/kernel"
	"eoi/internal/model"
	"eoi/internal/operating"
	"eoi/internal/runtime"
)

// ErrNoProvider is returned when an operating task cannot be dispatched
// because no enabled execution provider supplies its capability.
var ErrNoProvider = errors.New("no enabled provider")

// ErrStaleLease means the caller no longer owns the job it is trying to close.
// It is expected when a worker's lease expired and another worker re-claimed
// the job; the stale result must be discarded.
var ErrStaleLease = errors.New("stale lease")

type ModelRelease struct {
	TenantID       string          `json:"tenant_id"`
	Version        string          `json:"version"`
	Digest         string          `json:"digest"`
	Status         string          `json:"status"`
	ReleaseStatus  string          `json:"release_status"`
	RolloutPercent int             `json:"rollout_percent"`
	Previous       string          `json:"previous_version,omitempty"`
	ApprovedBy     string          `json:"approved_by,omitempty"`
	ApprovedAt     *time.Time      `json:"approved_at,omitempty"`
	Notes          string          `json:"notes,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
	Package        *kernel.Package `json:"package,omitempty"`
}

func (s *Service) ModelReleases(ctx context.Context, tenantID string) ([]ModelRelease, error) {
	out := []ModelRelease{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT version, digest, status, release_status, rollout_percent, previous_version,
			approved_by, approved_at, notes, created_at, updated_at
			FROM eoi_core.model_package WHERE tenant_id=$1 ORDER BY updated_at DESC, version DESC`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r ModelRelease
			r.TenantID = tenantID
			if err := rows.Scan(&r.Version, &r.Digest, &r.Status, &r.ReleaseStatus, &r.RolloutPercent, &r.Previous,
				&r.ApprovedBy, &r.ApprovedAt, &r.Notes, &r.CreatedAt, &r.UpdatedAt); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) ModelRelease(ctx context.Context, tenantID, version string) (*ModelRelease, error) {
	var out ModelRelease
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var raw []byte
		out.TenantID = tenantID
		err := tx.QueryRow(ctx, `SELECT version, digest, status, release_status, rollout_percent, previous_version,
			approved_by, approved_at, notes, created_at, updated_at, package_json
			FROM eoi_core.model_package WHERE tenant_id=$1 AND version=$2`, tenantID, version).
			Scan(&out.Version, &out.Digest, &out.Status, &out.ReleaseStatus, &out.RolloutPercent, &out.Previous,
				&out.ApprovedBy, &out.ApprovedAt, &out.Notes, &out.CreatedAt, &out.UpdatedAt, &raw)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: model release %s", runtime.ErrNotFound, version)
		}
		if err != nil {
			return err
		}
		var pkg kernel.Package
		if err := json.Unmarshal(raw, &pkg); err != nil {
			return err
		}
		out.Package = &pkg
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *Service) CreateModelRelease(ctx context.Context, tenantID string, pkg kernel.Package, notes, actor string) (*ModelRelease, error) {
	if s.requireSigned && s.modelSigner == nil {
		return nil, fmt.Errorf("signed model required but EOI_MODEL_SIGNING_KEY is not configured")
	}
	var c *model.Compiled
	var signature *model.PackageSignature
	if s.modelSigner != nil {
		report, err := model.CompileDetailedSigned(pkg, s.modelSigner)
		if err != nil {
			return nil, err
		}
		c = &model.Compiled{Package: pkg, Digest: report.Digest}
		signature = report.Artifact.Signature
	} else {
		var err error
		c, err = model.Compile(pkg)
		if err != nil {
			return nil, err
		}
	}
	if err := s.EnsureTenant(ctx, tenantID, ""); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(c.Package)
	if err != nil {
		return nil, err
	}
	sigRaw, err := json.Marshal(signature)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	err = TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.model_package
			(tenant_id, version, digest, package_json, signature, status, release_status, notes, updated_at)
			VALUES ($1,$2,$3,$4::jsonb,$5::jsonb,'draft','draft',$6,$7)`, tenantID, c.Package.Version, c.Digest, raw, sigRaw, notes, now); err != nil {
			if uniqueViolation(err) {
				return fmt.Errorf("model release %s already exists", c.Package.Version)
			}
			return err
		}
		return appendReleaseEventTx(ctx, tx, tenantID, c.Package.Version, "created", actor, map[string]any{"digest": c.Digest, "signed": signature != nil})
	})
	if err != nil {
		return nil, err
	}
	return &ModelRelease{TenantID: tenantID, Version: c.Package.Version, Digest: c.Digest, Status: "draft", ReleaseStatus: "draft", Notes: notes, CreatedAt: now, UpdatedAt: now}, nil
}

func (s *Service) ApproveEOMElement(ctx context.Context, tenantID, version, elementID, actor string) (*kernel.Package, error) {
	var out *kernel.Package
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var packageJSON []byte
		var releaseStatus string
		if err := tx.QueryRow(ctx, `SELECT package_json, release_status FROM eoi_core.model_package
			WHERE tenant_id=$1 AND version=$2 FOR UPDATE`, tenantID, version).Scan(&packageJSON, &releaseStatus); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: model release %s", runtime.ErrNotFound, version)
			}
			return err
		}
		if releaseStatus != "draft" {
			return fmt.Errorf("model release %s is %s; EOM approval is only allowed on drafts", version, releaseStatus)
		}
		var pkg kernel.Package
		if err := json.Unmarshal(packageJSON, &pkg); err != nil {
			return fmt.Errorf("decode model package: %w", err)
		}
		if pkg.EOM == nil {
			return fmt.Errorf("model release %s has no EOM", version)
		}
		if err := pkg.EOM.ApproveElement(elementID, actor, time.Now().UTC().Format(time.RFC3339)); err != nil {
			return err
		}
		report, err := model.CompileDetailed(pkg)
		if err != nil {
			return err
		}
		encoded, err := json.Marshal(pkg)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.model_package SET package_json=$1::jsonb, digest=$2, updated_at=now()
			WHERE tenant_id=$3 AND version=$4`, encoded, report.Digest, tenantID, version); err != nil {
			return err
		}
		if err := appendReleaseEventTx(ctx, tx, tenantID, version, "eom_element_approved", actor, map[string]any{"element": elementID, "digest": report.Digest}); err != nil {
			return err
		}
		out = &pkg
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) PublishModelRelease(ctx context.Context, tenantID, version, actor string) (*ModelRelease, error) {
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var digest string
		var releaseStatus string
		var packageJSON []byte
		if err := tx.QueryRow(ctx, `SELECT digest, release_status, package_json FROM eoi_core.model_package WHERE tenant_id=$1 AND version=$2`, tenantID, version).Scan(&digest, &releaseStatus, &packageJSON); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: model release %s", runtime.ErrNotFound, version)
			}
			return err
		}
		var pkg kernel.Package
		if err := json.Unmarshal(packageJSON, &pkg); err != nil {
			return fmt.Errorf("decode model package: %w", err)
		}
		if pkg.EOM != nil {
			if err := kernel.RequireApprovedEOM(*pkg.EOM, pkg); err != nil {
				return fmt.Errorf("model release %s cannot be published: %w", version, err)
			}
		}
		if releaseStatus != "draft" && releaseStatus != "published" {
			return fmt.Errorf("model release %s is %s, expected draft", version, releaseStatus)
		}
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.model_package SET status='published', release_status='published',
			approved_by=$1, approved_at=now(), updated_at=now() WHERE tenant_id=$2 AND version=$3`, actor, tenantID, version); err != nil {
			return err
		}
		return appendReleaseEventTx(ctx, tx, tenantID, version, "published", actor, map[string]any{"digest": digest})
	})
	if err != nil {
		return nil, err
	}
	return s.ModelRelease(ctx, tenantID, version)
}

func (s *Service) GrayModelRelease(ctx context.Context, tenantID, version string, percent int, actor string) (*ModelRelease, error) {
	if percent < 1 || percent > 99 {
		return nil, fmt.Errorf("rollout percent must be 1..99")
	}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var digest, releaseStatus string
		if err := tx.QueryRow(ctx, `SELECT digest, release_status FROM eoi_core.model_package WHERE tenant_id=$1 AND version=$2`, tenantID, version).Scan(&digest, &releaseStatus); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: model release %s", runtime.ErrNotFound, version)
			}
			return err
		}
		if releaseStatus != "published" && releaseStatus != "gray" {
			return fmt.Errorf("model release %s is %s, expected published", version, releaseStatus)
		}
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.model_package SET status='gray', release_status='gray',
			rollout_percent=$1, updated_at=now() WHERE tenant_id=$2 AND version=$3`, percent, tenantID, version); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.active_model SET gray_version=$1, gray_percent=$2 WHERE tenant_id=$3`, version, percent, tenantID); err != nil {
			return err
		}
		return appendReleaseEventTx(ctx, tx, tenantID, version, "gray", actor, map[string]any{"digest": digest, "percent": percent})
	})
	if err != nil {
		return nil, err
	}
	return s.ModelRelease(ctx, tenantID, version)
}

func (s *Service) ActivateModelRelease(ctx context.Context, tenantID, version, actor string) (*ModelRelease, error) {
	// Verify the target before any mutation. Otherwise a strict-signature
	// deployment could flip active_model to an unsigned package and only fail
	// while building the response.
	compiled, err := s.loadModelVersion(ctx, tenantID, version)
	if err != nil {
		return nil, err
	}
	var previous string
	err = TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var releaseStatus string
		if err := tx.QueryRow(ctx, `SELECT release_status FROM eoi_core.model_package WHERE tenant_id=$1 AND version=$2`, tenantID, version).Scan(&releaseStatus); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: model release %s", runtime.ErrNotFound, version)
			}
			return err
		}
		if releaseStatus != "published" && releaseStatus != "gray" {
			return fmt.Errorf("model release %s is %s, expected published or gray", version, releaseStatus)
		}
		if err := tx.QueryRow(ctx, `SELECT version FROM eoi_core.active_model WHERE tenant_id=$1`, tenantID).Scan(&previous); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.model_package SET status='active', release_status='active',
			previous_version=$1, rollout_percent=0, updated_at=now() WHERE tenant_id=$2 AND version=$3`, previous, tenantID, version); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.model_package SET release_status='previous', updated_at=now()
			WHERE tenant_id=$1 AND version=$2 AND version<>$3`, tenantID, previous, version); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.active_model (tenant_id, version, digest, gray_version, gray_percent) VALUES ($1,$2,$3,'',0)
			ON CONFLICT (tenant_id) DO UPDATE SET version=EXCLUDED.version, digest=EXCLUDED.digest, gray_version='', gray_percent=0, updated_at=now()`, tenantID, version, compiled.Digest); err != nil {
			return err
		}
		return appendReleaseEventTx(ctx, tx, tenantID, version, "activated", actor, map[string]any{"previous": previous})
	})
	if err != nil {
		return nil, err
	}
	s.cacheModel(tenantID, compiled)
	s.setActive(tenantID, version)
	return s.ModelRelease(ctx, tenantID, version)
}

func (s *Service) RollbackModelRelease(ctx context.Context, tenantID, version, actor string) (*ModelRelease, error) {
	// Verify the target release before mutating. Rolling back to an unsigned
	// package must fail closed under EOI_REQUIRE_SIGNED_MODEL.
	var target string
	if err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT COALESCE(previous_version,'') FROM eoi_core.model_package WHERE tenant_id=$1 AND version=$2`, tenantID, version).Scan(&target); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: model release %s", runtime.ErrNotFound, version)
			}
			return err
		}
		if target == "" {
			return fmt.Errorf("model release %s has no previous version", version)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if _, err := s.loadModelVersion(ctx, tenantID, target); err != nil {
		return nil, err
	}
	var previous string
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT COALESCE(previous_version,'') FROM eoi_core.model_package WHERE tenant_id=$1 AND version=$2`, tenantID, version).Scan(&previous); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: model release %s", runtime.ErrNotFound, version)
			}
			return err
		}
		if previous == "" {
			return fmt.Errorf("model release %s has no previous version", version)
		}
		var digest string
		if err := tx.QueryRow(ctx, `SELECT digest FROM eoi_core.model_package WHERE tenant_id=$1 AND version=$2`, tenantID, previous).Scan(&digest); err != nil {
			return fmt.Errorf("previous release %s is unavailable", previous)
		}
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.model_package SET status='rolled_back', release_status='rolled_back', rollout_percent=0, updated_at=now() WHERE tenant_id=$1 AND version=$2`, tenantID, version); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.model_package SET status='active', release_status='active', updated_at=now() WHERE tenant_id=$1 AND version=$2`, tenantID, previous); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.active_model SET version=$1, digest=$2, gray_version='', gray_percent=0, updated_at=now() WHERE tenant_id=$3`, previous, digest, tenantID); err != nil {
			return err
		}
		return appendReleaseEventTx(ctx, tx, tenantID, version, "rolled_back", actor, map[string]any{"previous": previous})
	})
	if err != nil {
		return nil, err
	}
	if pkg := mustPackage(ctx, s, tenantID, previous); pkg != nil {
		if c, err := model.Compile(*pkg); err == nil {
			s.cacheModel(tenantID, c)
			s.setActive(tenantID, previous)
		}
	}
	return s.ModelRelease(ctx, tenantID, version)
}

func (s *Service) ModelDiff(ctx context.Context, tenantID, baseVersion, nextVersion string) (*model.Diff, *model.Impact, error) {
	base, err := s.loadModelVersion(ctx, tenantID, baseVersion)
	if err != nil {
		return nil, nil, err
	}
	next, err := s.loadModelVersion(ctx, tenantID, nextVersion)
	if err != nil {
		return nil, nil, err
	}
	diff := model.DiffPackages(base.Package, next.Package)
	impact := model.ImpactOf(base.Package, next.Package, diff)
	return &diff, &impact, nil
}

func (s *Service) loadModelVersion(ctx context.Context, tenantID, version string) (*model.Compiled, error) {
	var out *model.Compiled
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var raw []byte
		var digest string
		var sigRaw []byte
		if err := tx.QueryRow(ctx, `SELECT package_json, digest, COALESCE(signature,'null'::jsonb) FROM eoi_core.model_package WHERE tenant_id=$1 AND version=$2`, tenantID, version).Scan(&raw, &digest, &sigRaw); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: model release %s", runtime.ErrNotFound, version)
			}
			return err
		}
		c, err := model.CompileBytes(raw)
		if err != nil {
			return err
		}
		if c.Digest != digest {
			return fmt.Errorf("model digest mismatch for %s/%s", tenantID, version)
		}
		if err := s.verifyStoredModel(c.Package, c.Digest, sigRaw); err != nil {
			return err
		}
		out = c
		return nil
	})
	return out, err
}

func appendReleaseEventTx(ctx context.Context, tx pgx.Tx, tenantID, version, action, actor string, detail map[string]any) error {
	raw, _ := json.Marshal(detail)
	_, err := tx.Exec(ctx, `INSERT INTO eoi_core.model_release_event
		(tenant_id, seq, version, action, actor_id, detail, at)
		VALUES ($1, (SELECT COALESCE(MAX(seq),0)+1 FROM eoi_core.model_release_event WHERE tenant_id=$1), $2,$3,$4,$5::jsonb, now())`,
		tenantID, version, action, actor, raw)
	return err
}

func (s *Service) selectModelVersionTx(ctx context.Context, tx pgx.Tx, tenantID, entityID string) (string, error) {
	var active, gray string
	var percent int
	err := tx.QueryRow(ctx, `SELECT version, COALESCE(gray_version,''), COALESCE(gray_percent,0) FROM eoi_core.active_model WHERE tenant_id=$1`, tenantID).
		Scan(&active, &gray, &percent)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("%w: tenant has no active model", runtimeNotFound())
	}
	if err != nil {
		return "", err
	}
	if gray != "" && percent > 0 && rolloutHit(tenantID, entityID, percent) {
		return gray, nil
	}
	return active, nil
}

func rolloutHit(tenantID, entityID string, percent int) bool {
	sum := sha256.Sum256([]byte(tenantID + "\x00" + entityID))
	return int(sum[0])%100 < percent
}

func runtimeNotFound() error { return runtime.ErrNotFound }

// mustPackage loads and compiles a release for cache warming. Compilation
// failures are ignored by Activate because the release was already validated.
func mustPackage(ctx context.Context, s *Service, tenantID, version string) *kernel.Package {
	c, err := s.loadModelVersion(ctx, tenantID, version)
	if err != nil {
		return nil
	}
	return &c.Package
}

type OperatingSnapshot struct {
	Goals      []operating.Goal             `json:"goals"`
	Objectives []operating.Objective        `json:"objectives"`
	Activities []operating.Activity         `json:"activities"`
	Tasks      []operating.Task             `json:"tasks"`
	Executions []operating.Execution        `json:"executions"`
	Outcomes   map[string]operating.Outcome `json:"outcomes"`
}

func (s *Service) CreateOperatingGoal(ctx context.Context, tenantID string, goal operating.Goal) (*operating.Goal, error) {
	if goal.ID == "" || goal.Name == "" || goal.Owner == "" {
		return nil, fmt.Errorf("%w: goal id, name and owner are required", operating.ErrInvalid)
	}
	if goal.Status == "" {
		goal.Status = "active"
	}
	goal.TenantID = tenantID
	if err := s.EnsureTenant(ctx, tenantID, ""); err != nil {
		return nil, err
	}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.operating_goal
			(tenant_id, goal_id, name, owner, capability, metric, target, status)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
			ON CONFLICT (tenant_id, goal_id) DO UPDATE SET name=EXCLUDED.name, owner=EXCLUDED.owner,
			capability=EXCLUDED.capability, metric=EXCLUDED.metric, target=EXCLUDED.target,
			status=EXCLUDED.status, updated_at=now()`,
			tenantID, goal.ID, goal.Name, goal.Owner, goal.Capability, goal.Metric, goal.Target, goal.Status)
		return err
	})
	if err != nil {
		return nil, err
	}
	goal.TenantID = tenantID
	return &goal, nil
}

func (s *Service) ListOperatingGoals(ctx context.Context, tenantID string) ([]operating.Goal, error) {
	out := []operating.Goal{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT goal_id, name, owner, capability, metric, target, status FROM eoi_core.operating_goal WHERE tenant_id=$1 ORDER BY created_at DESC`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var g operating.Goal
			g.TenantID = tenantID
			if err := rows.Scan(&g.ID, &g.Name, &g.Owner, &g.Capability, &g.Metric, &g.Target, &g.Status); err != nil {
				return err
			}
			out = append(out, g)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) CreateOperatingPlan(ctx context.Context, tenantID string, goal operating.Goal, specs []operating.TaskSpec) (*operating.Plan, error) {
	if _, err := s.CreateOperatingGoal(ctx, tenantID, goal); err != nil {
		return nil, err
	}
	act, err := operating.NewPlanner().Plan(goal, specs)
	if err != nil {
		return nil, err
	}
	act.TenantID = tenantID
	err = TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.operating_activity (tenant_id, activity_id, goal_id, status) VALUES ($1,$2,$3,$4) ON CONFLICT (tenant_id, activity_id) DO UPDATE SET status=EXCLUDED.status, updated_at=now()`, tenantID, act.ID, act.GoalID, act.Status); err != nil {
			return err
		}
		for _, task := range act.Tasks {
			deps, _ := json.Marshal(task.DependsOn)
			if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.operating_task
				(tenant_id, task_id, activity_id, name, owner, capability, depends_on, status, priority, risk, max_attempts)
				VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb,$8,$9,$10,$11)
				ON CONFLICT (tenant_id, task_id) DO UPDATE SET name=EXCLUDED.name, owner=EXCLUDED.owner,
				capability=EXCLUDED.capability, depends_on=EXCLUDED.depends_on, priority=EXCLUDED.priority,
				risk=EXCLUDED.risk, max_attempts=EXCLUDED.max_attempts, updated_at=now()`,
				tenantID, task.ID, task.ActivityID, task.Name, task.Owner, task.Capability, deps, task.Status, task.Priority, task.Risk, task.MaxAttempts); err != nil {
				return err
			}
		}
		out := operating.Evaluate(act)
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.operating_outcome
			(tenant_id, activity_id, total, completed, failed, blocked, goal_met)
			VALUES ($1,$2,$3,$4,$5,$6,$7) ON CONFLICT (tenant_id, activity_id) DO UPDATE SET
			total=EXCLUDED.total, completed=EXCLUDED.completed, failed=EXCLUDED.failed,
			blocked=EXCLUDED.blocked, goal_met=EXCLUDED.goal_met, updated_at=now()`,
			tenantID, act.ID, out.Total, out.Completed, out.Failed, out.Blocked, out.GoalMet); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &operating.Plan{Goal: goal, Activity: *act, Outcome: operating.Evaluate(act)}, nil
}

func (s *Service) OperatingSnapshot(ctx context.Context, tenantID string) (*OperatingSnapshot, error) {
	snap := &OperatingSnapshot{Goals: []operating.Goal{}, Objectives: []operating.Objective{}, Activities: []operating.Activity{}, Tasks: []operating.Task{}, Executions: []operating.Execution{}, Outcomes: map[string]operating.Outcome{}}
	goals, err := s.ListOperatingGoals(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	snap.Goals = goals
	objectives, err := s.ListOperatingObjectives(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	snap.Objectives = objectives
	err = TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT activity_id, goal_id, status, created_at FROM eoi_core.operating_activity WHERE tenant_id=$1 ORDER BY created_at DESC`, tenantID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var a operating.Activity
			if err := rows.Scan(&a.ID, &a.GoalID, &a.Status, &a.CreatedAt); err != nil {
				rows.Close()
				return err
			}
			a.TenantID = tenantID
			snap.Activities = append(snap.Activities, a)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		rows, err = tx.Query(ctx, `SELECT task_id, activity_id, name, owner, capability, depends_on, status, priority, risk, max_attempts, updated_at FROM eoi_core.operating_task WHERE tenant_id=$1 ORDER BY priority DESC, updated_at DESC`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var t operating.Task
			var deps []byte
			if err := rows.Scan(&t.ID, &t.ActivityID, &t.Name, &t.Owner, &t.Capability, &deps, &t.Status, &t.Priority, &t.Risk, &t.MaxAttempts, &t.UpdatedAt); err != nil {
				return err
			}
			_ = json.Unmarshal(deps, &t.DependsOn)
			snap.Tasks = append(snap.Tasks, t)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		rows2, err := tx.Query(ctx, `SELECT activity_id, total, completed, failed, blocked, goal_met, metric, target, actual, variance, direction, guardrails, attribution, evaluated_at FROM eoi_core.operating_outcome WHERE tenant_id=$1`, tenantID)
		if err != nil {
			return err
		}
		defer rows2.Close()
		for rows2.Next() {
			var id string
			var o operating.Outcome
			var gRaw, aRaw []byte
			var evaluatedAt *time.Time
			if err := rows2.Scan(&id, &o.Total, &o.Completed, &o.Failed, &o.Blocked, &o.GoalMet,
				&o.Metric, &o.Target, &o.Actual, &o.Variance, &o.Direction, &gRaw, &aRaw, &evaluatedAt); err != nil {
				return err
			}
			if evaluatedAt != nil {
				o.EvaluatedAt = *evaluatedAt
			}
			_ = json.Unmarshal(gRaw, &o.Guardrails)
			_ = json.Unmarshal(aRaw, &o.Attribution)
			snap.Outcomes[id] = o
		}
		if err := rows2.Err(); err != nil {
			return err
		}
		rows3, err := tx.Query(ctx, `SELECT execution_id, task_id, activity_id, provider_id, provider_kind, status, request_id, grant_id, outcome, started_at, finished_at, evidence
			FROM eoi_core.operating_execution WHERE tenant_id=$1 ORDER BY started_at DESC`, tenantID)
		if err != nil {
			return err
		}
		defer rows3.Close()
		for rows3.Next() {
			var e operating.Execution
			var evidenceRaw []byte
			var finishedAt *time.Time
			if err := rows3.Scan(&e.ID, &e.TaskID, &e.ActivityID, &e.ProviderID, &e.ProviderKind,
				&e.Status, &e.RequestID, &e.GrantID, &e.Outcome, &e.StartedAt, &finishedAt, &evidenceRaw); err != nil {
				return err
			}
			if finishedAt != nil {
				e.FinishedAt = finishedAt
			}
			e.TenantID = tenantID
			_ = json.Unmarshal(evidenceRaw, &e.Evidence)
			snap.Executions = append(snap.Executions, e)
		}
		return rows3.Err()
	})
	if err != nil {
		return nil, err
	}
	return snap, nil
}

func (s *Service) UpdateOperatingTask(ctx context.Context, tenantID, taskID, status string) (*operating.Task, error) {
	var result *operating.Task
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var t operating.Task
		var deps []byte
		err := tx.QueryRow(ctx, `SELECT task_id, activity_id, name, owner, capability, depends_on, status, priority, risk, max_attempts, updated_at
			FROM eoi_core.operating_task WHERE tenant_id=$1 AND task_id=$2 FOR UPDATE`, tenantID, taskID).
			Scan(&t.ID, &t.ActivityID, &t.Name, &t.Owner, &t.Capability, &deps, &t.Status, &t.Priority, &t.Risk, &t.MaxAttempts, &t.UpdatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: task %s", runtime.ErrNotFound, taskID)
		}
		if err != nil {
			return err
		}
		_ = json.Unmarshal(deps, &t.DependsOn)
		act := &operating.Activity{ID: t.ActivityID, GoalID: "", Tasks: []operating.Task{t}}
		if status == "running" || status == "assigned" {
			return fmt.Errorf("%w: task %s execution state must be created through dispatch, not PATCH", operating.ErrInvalid, t.ID)
		}
		if err := operating.NewPlanner().Apply(act, taskID, status); err != nil {
			return err
		}
		t = act.Tasks[0]
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.operating_task SET status=$1, updated_at=now() WHERE tenant_id=$2 AND task_id=$3`, t.Status, tenantID, taskID); err != nil {
			return err
		}
		out, err := s.recomputeOutcomeTx(ctx, tx, tenantID, t.ActivityID)
		if err != nil {
			return err
		}
		t.UpdatedAt = time.Now().UTC()
		result = &t
		_ = out
		return nil
	})
	return result, err
}

func (s *Service) DispatchOperatingTask(ctx context.Context, tenantID, taskID, requestID string) (*operating.Task, []string, error) {
	return s.DispatchOperatingTaskWithInput(ctx, tenantID, taskID, requestID, nil)
}

// DispatchOperatingTaskWithInput lets the caller supply the business input a
// capability contract requires. The input is persisted on the task so a retry
// dispatches the exact same request instead of an empty one.
func (s *Service) DispatchOperatingTaskWithInput(ctx context.Context, tenantID, taskID, requestID string, input map[string]any) (*operating.Task, []string, error) {
	var task *operating.Task
	var jobs []string
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var t operating.Task
		var deps, inputRaw []byte
		err := tx.QueryRow(ctx, `SELECT task_id, activity_id, name, owner, capability, depends_on, status, priority, risk, max_attempts, input, updated_at
			FROM eoi_core.operating_task WHERE tenant_id=$1 AND task_id=$2 FOR UPDATE`, tenantID, taskID).
			Scan(&t.ID, &t.ActivityID, &t.Name, &t.Owner, &t.Capability, &deps, &t.Status, &t.Priority, &t.Risk, &t.MaxAttempts, &inputRaw, &t.UpdatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: task %s", runtime.ErrNotFound, taskID)
		}
		if err != nil {
			return err
		}
		_ = json.Unmarshal(deps, &t.DependsOn)
		_ = json.Unmarshal(inputRaw, &t.Input)
		if t.Input == nil {
			t.Input = map[string]any{}
		}
		for key, value := range input {
			t.Input[key] = value
		}
		if t.Status != "pending" && t.Status != "ready" && t.Status != "blocked" {
			return fmt.Errorf("task %s is %s", t.ID, t.Status)
		}
		for _, dep := range t.DependsOn {
			var depStatus string
			if err := tx.QueryRow(ctx, `SELECT status FROM eoi_core.operating_task WHERE tenant_id=$1 AND task_id=$2`, tenantID, dep).Scan(&depStatus); err != nil {
				return err
			}
			if depStatus != "completed" && depStatus != "cancelled" {
				return fmt.Errorf("dependency %s is %s", dep, depStatus)
			}
		}
		var attempt int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM eoi_core.operating_execution WHERE tenant_id=$1 AND task_id=$2`, tenantID, taskID).Scan(&attempt); err != nil {
			return err
		}
		attempt++
		if requestID == "" {
			requestID = "task:" + taskID + ":" + fmt.Sprint(attempt)
		}
		providerID, err := s.selectProviderTx(ctx, tx, tenantID, t.Capability)
		if err != nil {
			return err
		}
		if providerID == "" {
			return fmt.Errorf("%w for capability %s", ErrNoProvider, t.Capability)
		}
		var providerKind string
		if err := tx.QueryRow(ctx, `SELECT kind FROM eoi_core.provider_connection
			WHERE tenant_id=$1 AND provider_id=$2`, tenantID, providerID).Scan(&providerKind); err != nil {
			return err
		}
		executionID := "execution:" + taskID + ":" + fmt.Sprint(attempt)
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.operating_execution
			(tenant_id, execution_id, task_id, activity_id, provider_id, provider_kind, status, request_id)
			VALUES ($1,$2,$3,$4,$5,$6,'requested',$7)`,
			tenantID, executionID, taskID, t.ActivityID, providerID, providerKind, requestID); err != nil {
			return err
		}
		payload := map[string]any{"task_id": t.ID, "activity_id": t.ActivityID, "capability": t.Capability, "owner": t.Owner, "request_id": requestID, "risk": t.Risk, "execution_id": executionID}
		for key, value := range t.Input {
			// Runtime identity fields win: a task input can never rewrite the
			// execution it belongs to.
			if _, reserved := payload[key]; reserved {
				continue
			}
			payload[key] = value
		}
		rawInput, _ := json.Marshal(t.Input)
		var chosen string
		jobs, chosen, err = s.enqueueProviderJobsSelectedTx(ctx, tx, tenantID, requestID, "operating:"+executionID, executionID, t.Capability, payload)
		if err != nil {
			return err
		}
		// Enqueue is the only place that applies binding + SLO + contract rules,
		// so its choice is authoritative for the execution fact as well.
		if chosen != "" && chosen != providerID {
			if _, err := tx.Exec(ctx, `UPDATE eoi_core.operating_execution SET provider_id=$1
				WHERE tenant_id=$2 AND execution_id=$3`, chosen, tenantID, executionID); err != nil {
				return err
			}
		}
		t.Status = "assigned"
		t.UpdatedAt = time.Now().UTC()
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.operating_task SET status='assigned', input=$3::jsonb, updated_at=now() WHERE tenant_id=$1 AND task_id=$2`, tenantID, taskID, rawInput); err != nil {
			return err
		}
		task = &t
		return nil
	})
	return task, jobs, err
}

func (s *Service) recomputeOutcomeTx(ctx context.Context, tx pgx.Tx, tenantID, activityID string) (operating.Outcome, error) {
	rows, err := tx.Query(ctx, `SELECT status FROM eoi_core.operating_task WHERE tenant_id=$1 AND activity_id=$2`, tenantID, activityID)
	if err != nil {
		return operating.Outcome{}, err
	}
	defer rows.Close()
	act := operating.Activity{ID: activityID}
	for rows.Next() {
		var status string
		if err := rows.Scan(&status); err != nil {
			return operating.Outcome{}, err
		}
		act.Tasks = append(act.Tasks, operating.Task{Status: status})
	}
	if err := rows.Err(); err != nil {
		return operating.Outcome{}, err
	}
	out := operating.Evaluate(&act)
	_, err = tx.Exec(ctx, `INSERT INTO eoi_core.operating_outcome
		(tenant_id, activity_id, total, completed, failed, blocked, goal_met)
		VALUES ($1,$2,$3,$4,$5,$6,$7) ON CONFLICT (tenant_id, activity_id) DO UPDATE SET
		total=EXCLUDED.total, completed=EXCLUDED.completed, failed=EXCLUDED.failed,
		blocked=EXCLUDED.blocked, goal_met=EXCLUDED.goal_met, updated_at=now()`,
		tenantID, activityID, out.Total, out.Completed, out.Failed, out.Blocked, out.GoalMet)
	return out, err
}
