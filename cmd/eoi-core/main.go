package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"html"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"eoi/internal/demo"
	"eoi/internal/eep"
	"eoi/internal/experience"
	"eoi/internal/governance"
	"eoi/internal/kernel"
	"eoi/internal/kms"
	"eoi/internal/model"
	"eoi/internal/pg"
	"eoi/internal/pilot"
	"eoi/internal/platform"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: eoi-core <validate|verify|evolve|project|generate|demo|demo-reset|pilot-reset|provision|migrate|preflight|serve|healthcheck> [flags]")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "validate":
		if err := runValidate(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
	case "verify":
		if err := runVerify(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
	case "evolve":
		if err := runEvolve(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
	case "project":
		if err := runProject(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
	case "generate":
		if err := runGenerate(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
	case "demo":
		if err := runDemo(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
	case "demo-reset":
		if err := runDemoReset(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
	case "pilot-reset":
		if err := runPilotReset(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
	case "provision":
		if err := runProvision(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
	case "migrate":
		if err := runMigrate(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
	case "preflight":
		if err := runPreflight(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
	case "serve":
		if err := runServe(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
	case "healthcheck":
		if err := runHealthcheck(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
	default:
		fmt.Println("usage: eoi-core <validate|verify|evolve|project|generate|demo|demo-reset|pilot-reset|provision|migrate|preflight|serve|healthcheck> [flags]")
		os.Exit(2)
	}
}

func runPilotReset(args []string) error {
	fs := flag.NewFlagSet("pilot-reset", flag.ContinueOnError)
	dsn := fs.String("dsn", os.Getenv("EOI_PG_DSN"), "PostgreSQL app DSN")
	base := fs.String("base", filepath.Join("domainpacks", "clinic_pilot.json"), "clinic pilot domain pack")
	kmsKey := fs.String("kms-key-file", filepath.Join("artifacts", "kms.key"), "local KMS key file for encrypted connector auth")
	kmsAutoInit := fs.Bool("kms-auto-init", true, "create the local KMS key file when missing")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *dsn == "" {
		return fmt.Errorf("pilot-reset requires -dsn or EOI_PG_DSN")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, *dsn)
	if err != nil {
		return fmt.Errorf("connect postgres: %w", err)
	}
	defer pool.Close()
	svc := pg.New(pool)
	kp, err := kms.LoadLocal(*kmsKey, *kmsAutoInit)
	if err != nil {
		return fmt.Errorf("load local KMS: %w", err)
	}
	svc.SetKMS(kp)
	info, err := pilot.Reset(ctx, svc, *base)
	if err != nil {
		return err
	}
	raw, _ := json.MarshalIndent(info, "", "  ")
	fmt.Printf("pilot-reset ok\nt%s\n", raw)
	return nil
}

func runValidate(args []string) error {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	dir := fs.String("packs", "domainpacks", "domain pack directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	paths, err := filepath.Glob(filepath.Join(*dir, "*.json"))
	if err != nil {
		return err
	}
	for _, path := range paths {
		c, err := model.Load(path)
		if err != nil {
			return err
		}
		fmt.Printf("%s %s %s\n", c.Package.ID, c.Package.Version, c.Digest[:12])
	}
	return nil
}

func runDemo(args []string) error {
	fs := flag.NewFlagSet("demo", flag.ContinueOnError)
	dir := fs.String("packs", "domainpacks", "domain pack directory")
	out := fs.String("out", filepath.Join("artifacts", "eoi-core-ui.html"), "output HTML")
	if err := fs.Parse(args); err != nil {
		return err
	}
	page, err := buildDemoPage(*dir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(*out, page, 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote %s\n", *out)
	return nil
}

func runDemoReset(args []string) error {
	fs := flag.NewFlagSet("demo-reset", flag.ContinueOnError)
	dsn := fs.String("dsn", os.Getenv("EOI_PG_DSN"), "PostgreSQL app DSN")
	base := fs.String("base", demo.DefaultBasePath(), "base domain pack")
	skipVerify := fs.Bool("skip-verify", false, "skip post-reset verification")
	kmsKey := fs.String("kms-key-file", filepath.Join("artifacts", "kms.key"), "local KMS key file for encrypted connector auth")
	kmsAutoInit := fs.Bool("kms-auto-init", true, "create the local KMS key file when missing")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *dsn == "" {
		return fmt.Errorf("demo-reset requires -dsn or EOI_PG_DSN")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, *dsn)
	if err != nil {
		return fmt.Errorf("connect postgres: %w", err)
	}
	defer pool.Close()
	svc := pg.New(pool)
	if *kmsKey != "" {
		kp, err := kms.LoadLocal(*kmsKey, *kmsAutoInit)
		if err != nil {
			return fmt.Errorf("load local KMS: %w", err)
		}
		svc.SetKMS(kp)
	}
	info, err := demo.Reset(ctx, svc, *base)
	if err != nil {
		return err
	}
	if !*skipVerify {
		if err := demo.Verify(ctx, svc); err != nil {
			return fmt.Errorf("demo verification: %w", err)
		}
	}
	raw, _ := json.MarshalIndent(info, "", "  ")
	fmt.Printf("demo-reset ok\n%s\n", raw)
	return nil
}

type scenario struct {
	pack      string
	tenant    string
	entity    string
	id        string
	attrs     map[string]any
	command   string
	workspace string
}

func demoScenarios() []scenario {
	return []scenario{
		{"sales_order", "sales", "SalesOrder", "o1", map[string]any{"customer_id": "c1", "amount": 1280}, "ConfirmOrder", "sales_workspace"},
		{"service_ticket", "service", "ServiceTicket", "s1", map[string]any{"asset_id": "a1", "priority": "high"}, "AssignTicket", "dispatch_workspace"},
		{"equipment_maintenance", "maintenance", "MaintenanceOrder", "m1", map[string]any{"equipment_id": "e1", "window": "2026-12-01 09:00"}, "ScheduleMaintenance", "maintenance_planner"},
	}
}

func buildDemoPage(dir string) ([]byte, error) {
	p := platform.New()
	var sections []string
	for _, sc := range demoScenarios() {
		c, err := model.Load(filepath.Join(dir, sc.pack+".json"))
		if err != nil {
			return nil, err
		}
		if err := p.Load(sc.tenant, c); err != nil {
			return nil, err
		}
		for _, w := range c.Package.Workspaces {
			for _, role := range w.Roles {
				for _, cmd := range c.Package.Commands {
					p.Allow(role, cmd.Permission)
				}
			}
		}
		if _, err := p.Create(sc.tenant, sc.entity, sc.id, sc.attrs); err != nil {
			return nil, err
		}
		cmd, ok := c.Package.Command(sc.entity, sc.command)
		if !ok {
			return nil, fmt.Errorf("%s missing command %s", sc.pack, sc.command)
		}
		actor := governance.Identity{TenantID: sc.tenant, ID: "demo-human-" + sc.tenant, Kind: "human", Roles: []string{firstRole(c.Package, sc.workspace)}}
		g, err := p.IssueGrant(actor, eep.Grant{
			ID: "demo-grant-" + sc.tenant, TenantID: sc.tenant, OwnerID: "demo-owner", OwnerKind: "human",
			ActorID: actor.ID, Capability: cmd.Capability, EntityType: sc.entity, EntityID: sc.id,
			Permission: cmd.Permission, Risk: cmd.Risk, MaxCalls: 1, ExpiresAt: time.Now().Add(24 * time.Hour),
		})
		if err != nil {
			return nil, err
		}
		if _, err := p.Execute(platform.Request{
			ID: "demo-request-" + sc.tenant, TenantID: sc.tenant, Actor: actor, GrantID: g.ID,
			Capability: g.Capability, EntityType: sc.entity, EntityID: sc.id, Command: sc.command,
		}); err != nil {
			return nil, err
		}
		s, err := renderPack(c.Package, p, sc.tenant)
		if err != nil {
			return nil, err
		}
		sections = append(sections, s)
	}
	return renderPage(sections), nil
}

func renderPack(pkg kernel.Package, p *platform.Platform, tenant string) (string, error) {
	var b bytes.Buffer
	fmt.Fprintf(&b, `<section class="pack"><h2>%s <span>%s · %s</span></h2>`, html.EscapeString(pkg.ID), html.EscapeString(pkg.Version), html.EscapeString(tenant))
	for _, w := range pkg.Workspaces {
		if len(w.Roles) == 0 {
			continue
		}
		role := w.Roles[0]
		inst, err := p.Get(tenant, w.Entity, demoID(pkg.ID))
		if err != nil {
			continue
		}
		view, err := experience.NewProjector(p.Policy()).Project(
			governance.Identity{TenantID: tenant, ID: "demo-viewer", Kind: "human", Roles: []string{role}}, w, inst)
		if err != nil {
			continue
		}
		fmt.Fprintf(&b, `<div class="workspace"><div class="ws-head"><h3>%s</h3><span class="role">%s</span></div><table>`, html.EscapeString(w.Name), html.EscapeString(role))
		for _, f := range view.Fields {
			fmt.Fprintf(&b, `<tr><th>%s</th><td>%v</td></tr>`, html.EscapeString(f), html.EscapeString(fmt.Sprint(view.Values[f])))
		}
		fmt.Fprint(&b, `</table><div class="actions">`)
		if len(view.Actions) == 0 {
			fmt.Fprint(&b, `<span class="muted">no permitted action for this role</span>`)
		}
		for _, a := range view.Actions {
			fmt.Fprintf(&b, `<button>%s</button>`, html.EscapeString(a))
		}
		fmt.Fprint(&b, `</div></div>`)
	}
	fmt.Fprint(&b, `</section>`)
	return b.String(), nil
}

func firstRole(pkg kernel.Package, workspaceID string) string {
	for _, w := range pkg.Workspaces {
		if w.ID == workspaceID && len(w.Roles) > 0 {
			return w.Roles[0]
		}
	}
	return "operator"
}

func demoID(pack string) string {
	switch pack {
	case "sales_order":
		return "o1"
	case "service_ticket":
		return "s1"
	default:
		return "m1"
	}
}

func renderPage(sections []string) []byte {
	var b bytes.Buffer
	b.WriteString(`<!doctype html><html lang="en"><head><meta charset="utf-8"><title>EOI Core · Working Console</title><style>
:root{color-scheme:light}*{box-sizing:border-box}body{margin:0;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;background:#f5f6f8;color:#1c2430}
header{padding:28px 32px;background:#111827;color:#fff}header h1{margin:0;font-size:24px;letter-spacing:.5px}header p{margin:8px 0 0;color:#aab4c3;font-size:13px}
main{max-width:1200px;margin:24px auto;padding:0 24px;display:grid;gap:18px}
.pack{background:#fff;border:1px solid #e3e7ee;border-radius:14px;padding:20px 22px;box-shadow:0 2px 8px rgba(17,24,39,.04)}
.pack h2{margin:0 0 16px;font-size:18px}.pack h2 span{font-weight:400;color:#7b8798;font-size:12px;margin-left:8px}
.workspace{border:1px solid #edf0f4;border-radius:10px;padding:14px;margin-top:12px;background:#fbfcfd}
.ws-head{display:flex;justify-content:space-between;align-items:center;margin-bottom:10px}.ws-head h3{margin:0;font-size:15px}.role{font-size:11px;background:#eef4ff;color:#2454a6;border-radius:999px;padding:3px 8px}
table{width:100%;border-collapse:collapse;font-size:13px}th{text-align:left;color:#6b7787;font-weight:500;width:35%;padding:6px 4px;border-bottom:1px dashed #e5e9f0}td{padding:6px 4px;border-bottom:1px dashed #e5e9f0}
.actions{margin-top:12px;display:flex;gap:8px;flex-wrap:wrap}button{border:0;background:#1f6feb;color:#fff;padding:7px 12px;border-radius:8px;font-size:12px}
.muted{font-size:12px;color:#98a2b3}
footer{text-align:center;color:#98a2b3;font-size:12px;padding:24px}
</style></head><body><header><h1>EOI Core</h1><p>Industry-neutral enterprise operating kernel · Model-driven workspace · Demo data<br>行业无关的企业经营内核 · 模型驱动工作台 · 演示数据</p></header><main>`)
	for _, s := range sections {
		b.WriteString(s)
	}
	b.WriteString(`</main><footer>One kernel, three domain packs. The core has no industry semantics.<br>同一套内核，三份领域包。核心不含行业语义。</footer></body></html>`)
	return b.Bytes()
}
