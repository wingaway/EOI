package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"eoi/internal/model"
	"eoi/internal/projection"
)

func runProject(args []string) error {
	fs := flag.NewFlagSet("project", flag.ContinueOnError)
	pack := fs.String("pack", filepath.Join("domainpacks", "sales_order.json"), "model package")
	role := fs.String("role", "", "only project workspaces for this role")
	out := fs.String("out", filepath.Join("artifacts", "projection.html"), "output file")
	asJSON := fs.Bool("json", false, "emit the projection descriptor as JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	compiled, err := model.Load(*pack)
	if err != nil {
		return err
	}
	descriptor, err := projection.Project(compiled.Package, *role)
	if err != nil {
		return err
	}
	var data []byte
	if *asJSON {
		data, err = projection.RenderJSON(descriptor)
	} else {
		data, err = projection.RenderHTML(descriptor)
	}
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(*out, data, 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote %s (%d surfaces, role=%q)\n", *out, len(descriptor.Surfaces), *role)
	return nil
}
