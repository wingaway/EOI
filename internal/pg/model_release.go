package pg

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"eoi/internal/governance"
	"eoi/internal/kernel"
	"eoi/internal/model"
	"eoi/internal/verify"
)

// deriveModelReleaseTx turns an approved model change into a real, compiled and
// (when configured) signed model package. Before this existed "apply" only
// edited the objective row and wrote a JSON note, so the enterprise's declared
// model and the running objective could diverge with no artifact to review.
//
// The derived package is a draft: publishing and activation stay separate,
// auditable steps, and the previous version is recorded for rollback.
func (s *Service) deriveModelReleaseTx(ctx context.Context, tx pgx.Tx, tenantID string, proposalID, metric string, newTarget float64, changeSet *model.ChangeSet, proof *verify.ProofReport, actor string) (string, error) {
	var raw []byte
	var activeVersion string
	if err := tx.QueryRow(ctx, `SELECT version, package_json FROM eoi_core.model_package
		WHERE tenant_id=$1 AND release_status='active' ORDER BY updated_at DESC LIMIT 1`, tenantID).
		Scan(&activeVersion, &raw); err != nil {
		if err == pgx.ErrNoRows {
			return "", fmt.Errorf("no active model package to derive from")
		}
		return "", err
	}
	var pkg kernel.Package
	if err := json.Unmarshal(raw, &pkg); err != nil {
		return "", fmt.Errorf("decode active package: %w", err)
	}
	// Keep the pre-change package for the field-level migration plan. The
	// draft must be reviewable as a data migration, not only as a compile result.
	basePackage := pkg
	version, err := nextModelVersion(activeVersion)
	if err != nil {
		return "", err
	}
	version, err = nextFreeModelVersionTx(ctx, tx, tenantID, version)
	if err != nil {
		return "", err
	}
	if changeSet != nil && strings.TrimSpace(changeSet.TargetVersion) != "" && changeSet.TargetVersion != version {
		return "", fmt.Errorf("change set target version %s does not match derived release %s", changeSet.TargetVersion, version)
	}
	pkg.Version = version
	if changeSet == nil {
		pkg.Description = strings.TrimSpace(pkg.Description + " | derived from proposal " + proposalID)
	}
	if changeSet != nil {
		applied, err := model.ApplyToPackage(pkg, *changeSet)
		if err != nil {
			return "", fmt.Errorf("apply model change set: %w", err)
		}
		pkg = applied
		pkg.Version = version
	} else {
		updated := false
		for i := range pkg.Goals {
			if metric == "" || pkg.Goals[i].Metric == metric {
				pkg.Goals[i].Target = newTarget
				updated = true
				break
			}
		}
		if !updated && len(pkg.Goals) > 0 {
			pkg.Goals[0].Target = newTarget
		}
	}
	report, err := model.CompileDetailed(pkg)
	if err != nil {
		return "", fmt.Errorf("derived model does not compile: %w", err)
	}
	if changeSet != nil {
		if proof == nil {
			return "", fmt.Errorf("change set %s has no proof report", changeSet.ID)
		}
		if err := verify.RequireProof(*proof, pkg, report.Digest); err != nil {
			return "", fmt.Errorf("derived model is not proven: %w", err)
		}
	}
	diff := model.DiffPackages(basePackage, pkg)
	migration := model.PlanMigration(basePackage, pkg, diff)
	migrationRaw, err := json.Marshal(migration)
	if err != nil {
		return "", err
	}
	migrationRunID := fmt.Sprintf("migration:%s:%s:%d", activeVersion, version, time.Now().UTC().UnixNano())
	if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.model_migration_run
		(tenant_id, run_id, from_version, to_version, mode, percent, status, plan, actor)
		VALUES ($1,$2,$3,$4,'preview',100,'planned',$5::jsonb,$6)`,
		tenantID, migrationRunID, activeVersion, version, migrationRaw, actor); err != nil {
		return "", err
	}
	sigRaw := []byte("null")
	if s.modelSigner != nil {
		signed, err := model.SignArtifact(pkg, s.modelSigner)
		if err != nil {
			return "", err
		}
		sigRaw, err = json.Marshal(signed.Signature)
		if err != nil {
			return "", err
		}
	} else if s.requireSigned {
		return "", fmt.Errorf("signed model required but no signing key is configured")
	}
	encoded, err := json.Marshal(pkg)
	if err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.model_package
		(tenant_id, version, digest, package_json, signature, status, release_status, previous_version, notes)
		VALUES ($1,$2,$3,$4::jsonb,$5::jsonb,'draft','draft',$6,$7)`,
		tenantID, version, report.Digest, encoded, sigRaw, activeVersion,
		"derived from model change proposal "+proposalID); err != nil {
		return "", err
	}
	if err := appendReleaseEventTx(ctx, tx, tenantID, version, "draft_created", actor, map[string]any{
		"digest": report.Digest, "proposal_id": proposalID, "previous_version": activeVersion, "target": newTarget,
	}); err != nil {
		return "", err
	}
	if err := appendAuditTx(ctx, tx, governance.AuditEntry{
		TenantID: tenantID, ActorID: actor, Action: "model.release.derived",
		Subject: version, Result: "draft",
	}); err != nil {
		return "", err
	}
	return version, nil
}

// nextModelVersion bumps the minor version: a target change changes behaviour,
// so it is not a patch-level edit.
func nextFreeModelVersionTx(ctx context.Context, tx pgx.Tx, tenantID, start string) (string, error) {
	candidate := start
	for attempts := 0; attempts < 10000; attempts++ {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM eoi_core.model_package
			WHERE tenant_id=$1 AND version=$2)`, tenantID, candidate).Scan(&exists); err != nil {
			return "", err
		}
		if !exists {
			return candidate, nil
		}
		next, err := nextModelVersion(candidate)
		if err != nil {
			return "", err
		}
		candidate = next
	}
	return "", fmt.Errorf("could not find a free model version after %s", start)
}

func nextModelVersion(version string) (string, error) {
	parts := strings.Split(strings.TrimPrefix(strings.TrimSpace(version), "v"), ".")
	if len(parts) < 2 {
		return "", fmt.Errorf("model version %q is not semver-like", version)
	}
	major, err := strconv.Atoi(parts[0])
	if err != nil {
		return "", fmt.Errorf("model version %q: %w", version, err)
	}
	minor, err := strconv.Atoi(parts[1])
	if err != nil {
		return "", fmt.Errorf("model version %q: %w", version, err)
	}
	return fmt.Sprintf("%d.%d.0", major, minor+1), nil
}

// MigrateEntityModelVersion re-pins every entity instance from one model
// version to another. Version pinning is intentional (an instance must know
// which model wrote it), but an operator needs an explicit way to move a
// cohort forward; this is that way, and it reports how many rows moved.
func (s *Service) MigrateEntityModelVersion(ctx context.Context, tenantID, fromVersion, toVersion, actor string) (int64, error) {
	if fromVersion == "" || toVersion == "" || fromVersion == toVersion {
		return 0, fmt.Errorf("from and to versions are required and must differ")
	}
	var moved int64
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var releaseStatus string
		if err := tx.QueryRow(ctx, `SELECT release_status FROM eoi_core.model_package
			WHERE tenant_id=$1 AND version=$2`, tenantID, toVersion).Scan(&releaseStatus); err != nil {
			if err == pgx.ErrNoRows {
				return fmt.Errorf("model version %s does not exist", toVersion)
			}
			return err
		}
		if releaseStatus != "published" && releaseStatus != "active" && releaseStatus != "gray" {
			return fmt.Errorf("model version %s is %s; publish it before migrating instances", toVersion, releaseStatus)
		}
		tag, err := tx.Exec(ctx, `UPDATE eoi_core.entity_instance SET model_version=$1, updated_at=now()
			WHERE tenant_id=$2 AND model_version=$3`, toVersion, tenantID, fromVersion)
		if err != nil {
			return err
		}
		moved = tag.RowsAffected()
		return appendAuditTx(ctx, tx, governance.AuditEntry{
			TenantID: tenantID, ActorID: actor, Action: "model.version.migrate",
			Subject: fromVersion + "->" + toVersion, Result: fmt.Sprintf("%d instances", moved),
		})
	})
	return moved, err
}
