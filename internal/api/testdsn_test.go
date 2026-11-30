package api

import (
	"os"
	"strings"
	"testing"
)

// apiTestDSN keeps HTTP integration tests off the pilot database for the same
// reason as pg.testDSN: they create tenants and would pollute operating views.
func apiTestDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("EOI_TEST_DSN")
	if dsn == "" {
		dsn = os.Getenv("EOI_PG_DSN")
	}
	if dsn == "" {
		t.Skip("EOI_TEST_DSN/EOI_PG_DSN not set; skipping PostgreSQL integration test")
	}
	if !strings.Contains(dsn, "eoi_core_test") && os.Getenv("EOI_ALLOW_PILOT_TESTS") != "1" {
		t.Fatalf("refusing to run API integration tests against %q: set EOI_TEST_DSN to an isolated test database", dsn)
	}
	return dsn
}
