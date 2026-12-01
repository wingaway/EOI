package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"eoi/internal/generator"
)

func runGenerate(args []string) error {
	fs := flag.NewFlagSet("generate", flag.ContinueOnError)
	entities := fs.Int("entities", 3, "number of synthetic entities")
	seed := fs.Int64("seed", 1, "deterministic seed")
	out := fs.String("out", "", "output package path; empty writes JSON to stdout")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *entities < 1 || *entities > 32 {
		return fmt.Errorf("entities must be between 1 and 32")
	}
	options := generator.DefaultOptions()
	options.Entities = *entities
	options.Seed = *seed
	pkg, err := generator.Generate(options)
	if err != nil {
		return err
	}
	raw, err := json.MarshalIndent(pkg, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if *out == "" {
		_, err = os.Stdout.Write(raw)
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(*out, raw, 0o644); err != nil {
		return err
	}
	cover := generator.Cover(pkg)
	fmt.Printf("wrote %s (%d entities, %d primitives)\n", *out, cover.Entities, len(cover.Primitives))
	return nil
}
