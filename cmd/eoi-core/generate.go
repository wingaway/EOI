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
	topology := fs.String("topology", "chain", "relation topology: chain, ring, star or mesh")
	stateProfile := fs.String("state-profile", "simple", "lifecycle profile: simple or guarded")
	space := fs.String("space", "", "write the whole topology x state-profile x seed model space to this directory")
	minimize := fs.Bool("minimize", false, "remove optional declarations while preserving compilation")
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
	options.Topology = *topology
	options.StateProfile = *stateProfile
	if *space != "" {
		if err := writeSpace(*space, options); err != nil {
			return err
		}
		return nil
	}
	pkg, err := generator.Generate(options)
	if err != nil {
		return err
	}
	if *minimize {
		pkg, err = generator.Minimize(pkg)
		if err != nil {
			return err
		}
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

func writeSpace(dir string, base generator.Options) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for i, variant := range generator.Variants() {
		options := base
		options.Topology = variant.Topology
		options.StateProfile = variant.StateProfile
		options.Seed = variant.Seed
		pkg, err := generator.Generate(options)
		if err != nil {
			return fmt.Errorf("variant %+v: %w", variant, err)
		}
		raw, err := json.MarshalIndent(pkg, "", "  ")
		if err != nil {
			return err
		}
		name := fmt.Sprintf("%02d-%s-%s-%d.json", i+1, variant.Topology, variant.StateProfile, variant.Seed)
		if err := os.WriteFile(filepath.Join(dir, name), append(raw, '\n'), 0o644); err != nil {
			return err
		}
	}
	fmt.Printf("wrote %d models to %s\n", len(generator.Variants()), dir)
	return nil
}
