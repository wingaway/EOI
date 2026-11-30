package main

import (
	"bytes"
	"testing"
)

func TestDemoPageContainsThreeDomainPacks(t *testing.T) {
	page, err := buildDemoPage("../../domainpacks")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"sales_order", "service_ticket", "equipment_maintenance", "confirmed", "assigned", "scheduled"} {
		if !bytes.Contains(page, []byte(want)) {
			t.Fatalf("demo page missing %q", want)
		}
	}
}
