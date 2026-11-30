package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"eoi/internal/model"
	"eoi/internal/pg"
)

func runProvision(args []string) error {
	fs := flag.NewFlagSet("provision", flag.ContinueOnError)
	dsn := fs.String("dsn", os.Getenv("EOI_PG_DSN"), "PostgreSQL DSN (or EOI_PG_DSN)")
	tenant := fs.String("tenant", "", "tenant ID")
	pack := fs.String("pack", "", "domain pack JSON path")
	name := fs.String("name", "", "tenant display name")
	plan := fs.String("plan", "free", "commercial plan code")
	var roles csvFlag
	fs.Var(&roles, "roles", "roles to grant (default: every role in the pack)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *tenant == "" || *pack == "" {
		return errors.New("-tenant and -pack are required")
	}
	if err := validateTenantID(*tenant); err != nil {
		return err
	}
	if *dsn == "" {
		return errors.New("-dsn or EOI_PG_DSN is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool, err := pg.Open(ctx, *dsn)
	if err != nil {
		return err
	}
	defer pool.Close()
	svc := pg.New(pool)
	if err := svc.ProvisionTenant(ctx, *tenant, *name, *plan); err != nil {
		return err
	}
	c, err := model.Load(*pack)
	if err != nil {
		return err
	}
	if err := svc.Load(ctx, *tenant, c); err != nil {
		return err
	}
	granted := map[string]bool{}
	for _, w := range c.Package.Workspaces {
		var allowedRoles []string
		if len(roles) == 0 {
			allowedRoles = w.Roles
		} else {
			allowedRoles = roles
		}
		for _, role := range allowedRoles {
			for _, action := range w.Actions {
				if err := svc.SetRolePermission(ctx, *tenant, role, action.Permission); err != nil {
					return err
				}
				granted[role+"→"+action.Permission] = true
			}
		}
	}
	for _, role := range []string{"admin", "platform-admin"} {
		for _, cmd := range c.Package.Commands {
			if err := svc.SetRolePermission(ctx, *tenant, role, cmd.Permission); err != nil {
				return err
			}
			granted[role+"→"+cmd.Permission] = true
		}
	}
	fmt.Printf("tenant=%s model=%s v%s digest=%s role_permissions=%d\n", *tenant, c.Package.ID, c.Package.Version, c.Digest[:12], len(granted))
	return nil
}

func runMigrate(args []string) error {
	fs := flag.NewFlagSet("migrate", flag.ContinueOnError)
	dsn := fs.String("dsn", os.Getenv("EOI_PG_OWNER_DSN"), "owner PostgreSQL DSN (or EOI_PG_OWNER_DSN)")
	replay := fs.Bool("replay", false, "drop EOI schemas and apply every migration from zero")
	rollback := fs.Bool("rollback", false, "drop EOI schemas without reapplying migrations")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *replay && *rollback {
		return errors.New("-replay and -rollback are mutually exclusive")
	}
	if *dsn == "" {
		return errors.New("-dsn or EOI_PG_OWNER_DSN is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pg.Open(ctx, *dsn)
	if err != nil {
		return err
	}
	defer pool.Close()
	if *rollback {
		if err := pg.MigrateRollback(ctx, pool); err != nil {
			return err
		}
		fmt.Println("migrations rolled back (schemas dropped)")
		return nil
	}
	if *replay {
		if err := pg.MigrateReplay(ctx, pool); err != nil {
			return err
		}
		fmt.Println("migrations replayed from zero")
		return nil
	}
	if err := pg.Migrate(ctx, pool); err != nil {
		return err
	}
	fmt.Println("migrations applied")
	return nil
}
