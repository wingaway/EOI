package verify

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DefaultScriptPath returns the proof script that belongs to a model package.
// A package may keep its script next to it (`foo.script.json`) or in a
// `proofs/` directory (`proofs/foo.script.json`). The second form keeps the
// domain-pack directory readable while still making every shipped model
// provable by convention instead of by an operator remembering a flag.
func DefaultScriptPath(packPath string) string {
	ext := filepath.Ext(packPath)
	base := strings.TrimSuffix(packPath, ext)
	candidates := []string{
		base + ".script.json",
		filepath.Join(filepath.Dir(packPath), "proofs", filepath.Base(base)+".script.json"),
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}

// LoadDefaultScript loads the conventional proof script for a package. A
// missing script is not an error: strict verification will report I7/I8 as
// unchecked and fail, which is the correct outcome for an unproven package.
func LoadDefaultScript(packPath string) (*Script, error) {
	scriptPath := DefaultScriptPath(packPath)
	if scriptPath == "" {
		return nil, nil
	}
	script, err := LoadScript(scriptPath)
	if err != nil {
		return nil, fmt.Errorf("load proof script %s: %w", scriptPath, err)
	}
	return script, nil
}
