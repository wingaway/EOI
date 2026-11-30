package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"eoi/internal/preflight"
)

func runPreflight(args []string) error {
	fs := flag.NewFlagSet("preflight", flag.ContinueOnError)
	config := fs.String("config", "", "KEY=VALUE environment file to load before checking")
	asJSON := fs.Bool("json", false, "print the report as JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *config != "" {
		if err := loadEnvFile(*config); err != nil {
			return err
		}
	}
	report := preflight.FromEnviron()
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			return err
		}
	} else {
		for _, f := range report.Findings {
			severity := "error"
			if f.Warning {
				severity = "warning"
			}
			fmt.Printf("[%s] %s: %s\n", severity, f.Code, f.Message)
		}
		if report.OK {
			fmt.Println("preflight ok")
		}
	}
	if !report.OK {
		return fmt.Errorf("preflight failed with %d error(s)", len(report.Errors()))
	}
	return nil
}
