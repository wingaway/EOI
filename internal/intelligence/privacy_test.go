package intelligence

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

type captureCompleter struct {
	in string
}

func (c *captureCompleter) CompleteJSON(_ context.Context, _, user, _ string) (json.RawMessage, error) {
	c.in = user
	return json.RawMessage(`{"facts":[]}`), nil
}

func TestPrivacyGatewayRedactsAndAudits(t *testing.T) {
	inner := &captureCompleter{}
	sink := &MemoryAuditSink{}
	gateway, err := NewPrivacyGateway(inner, PrivacyPolicy{
		TenantID: "t1", RedactEmails: true, RedactPhones: true, RedactIDs: true, RedactSecrets: true,
		SensitiveTerms: []string{"Project Falcon"},
	})
	if err != nil {
		t.Fatal(err)
	}
	gateway.Audit = sink
	_, err = gateway.CompleteJSON(context.Background(), "system", "contact a@b.com or 13800138000 about Project Falcon, key sk-abcdefghijklmnop", "{}")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(inner.in, "a@b.com") || strings.Contains(inner.in, "13800138000") || strings.Contains(inner.in, "Project Falcon") {
		t.Fatalf("sensitive text reached the provider: %s", inner.in)
	}
	events := sink.Snapshot()
	if len(events) != 1 || !events[0].Allowed || len(events[0].Redactions) == 0 {
		t.Fatalf("expected an allowed audited event, got %+v", events)
	}
}

func TestPrivacyGatewayEnforcesBudget(t *testing.T) {
	gateway, err := NewPrivacyGateway(&captureCompleter{}, PrivacyPolicy{TenantID: "t1", MaxInputBytes: 8})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gateway.CompleteJSON(context.Background(), "system", "this is too long", "{}"); err == nil {
		t.Fatal("expected input budget to reject the call")
	}
}
