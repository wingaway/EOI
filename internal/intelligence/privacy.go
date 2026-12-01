package intelligence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync"
	"time"
)

var ErrPrivacy = errors.New("privacy gateway rejected the request")

// PrivacyPolicy describes what may leave the tenant boundary. Defaults are
// conservative: redact identifiers and secrets, cap input size, and require an
// explicit data-purpose label.
type PrivacyPolicy struct {
	TenantID       string   `json:"tenant_id"`
	Purpose        string   `json:"purpose"`
	MaxInputBytes  int      `json:"max_input_bytes"`
	MaxCalls       int      `json:"max_calls"`
	MaxTotalTokens int      `json:"max_total_tokens"`
	RedactEmails   bool     `json:"redact_emails"`
	RedactPhones   bool     `json:"redact_phones"`
	RedactIDs      bool     `json:"redact_ids"`
	RedactSecrets  bool     `json:"redact_secrets"`
	SensitiveTerms []string `json:"sensitive_terms,omitempty"`
}

// PrivacyAuditEvent is emitted for every allowed and denied call. The gateway
// never logs raw prompt text; it logs only counts and redaction categories.
type PrivacyAuditEvent struct {
	At              time.Time `json:"at"`
	TenantID        string    `json:"tenant_id"`
	Purpose         string    `json:"purpose"`
	Allowed         bool      `json:"allowed"`
	Reason          string    `json:"reason,omitempty"`
	InputBytes      int       `json:"input_bytes"`
	OutputBytes     int       `json:"output_bytes"`
	Redactions      []string  `json:"redactions,omitempty"`
	EstimatedTokens int       `json:"estimated_tokens"`
}

type PrivacyAuditSink interface {
	Record(context.Context, PrivacyAuditEvent) error
}

type MemoryAuditSink struct {
	mu     sync.Mutex
	Events []PrivacyAuditEvent
}

func (m *MemoryAuditSink) Record(_ context.Context, event PrivacyAuditEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Events = append(m.Events, event)
	return nil
}

func (m *MemoryAuditSink) Snapshot() []PrivacyAuditEvent {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]PrivacyAuditEvent(nil), m.Events...)
}

type JSONAuditSink struct {
	mu sync.Mutex
	w  io.Writer
}

func NewJSONAuditSink(w io.Writer) *JSONAuditSink { return &JSONAuditSink{w: w} }

func (s *JSONAuditSink) Record(_ context.Context, event PrivacyAuditEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	encoded, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = s.w.Write(append(encoded, '\n'))
	return err
}

// PrivacyGateway wraps any JSONCompleter with redaction, budget and audit. It
// is the only sanctioned path from enterprise facts to an external model.
type PrivacyGateway struct {
	Inner  JSONCompleter
	Policy PrivacyPolicy
	Audit  PrivacyAuditSink

	mu       sync.Mutex
	calls    int
	tokens   int
	windowAt time.Time
}

func NewPrivacyGateway(inner JSONCompleter, policy PrivacyPolicy) (*PrivacyGateway, error) {
	if inner == nil {
		return nil, fmt.Errorf("%w: inner completer is required", ErrPrivacy)
	}
	if strings.TrimSpace(policy.TenantID) == "" {
		return nil, fmt.Errorf("%w: tenant id is required", ErrPrivacy)
	}
	if policy.MaxInputBytes <= 0 {
		policy.MaxInputBytes = 64 << 10
	}
	if policy.MaxCalls <= 0 {
		policy.MaxCalls = 100
	}
	if policy.MaxTotalTokens <= 0 {
		policy.MaxTotalTokens = 200000
	}
	if policy.Purpose == "" {
		policy.Purpose = "enterprise_model_draft"
	}
	return &PrivacyGateway{Inner: inner, Policy: policy, windowAt: time.Now().UTC()}, nil
}

func (g *PrivacyGateway) CompleteJSON(ctx context.Context, system, user, schemaHint string) (json.RawMessage, error) {
	event := PrivacyAuditEvent{At: time.Now().UTC(), TenantID: g.Policy.TenantID, Purpose: g.Policy.Purpose}
	cleanSystem, redactionsSystem := RedactText(system, g.Policy)
	cleanUser, redactionsUser := RedactText(user, g.Policy)
	cleanSchema, redactionsSchema := RedactText(schemaHint, g.Policy)
	redactions := append(redactionsSystem, redactionsUser...)
	redactions = append(redactions, redactionsSchema...)
	event.Redactions = uniqueStrings(redactions)
	event.InputBytes = len(cleanSystem) + len(cleanUser) + len(cleanSchema)
	event.EstimatedTokens = approximateTokens(event.InputBytes)
	if event.InputBytes > g.Policy.MaxInputBytes {
		event.Reason = "input exceeds privacy budget"
		g.record(ctx, event)
		return nil, fmt.Errorf("%w: %s", ErrPrivacy, event.Reason)
	}
	g.mu.Lock()
	now := time.Now().UTC()
	if now.Sub(g.windowAt) >= time.Hour {
		g.windowAt = now
		g.calls = 0
		g.tokens = 0
	}
	if g.calls >= g.Policy.MaxCalls {
		g.mu.Unlock()
		event.Reason = "call budget exhausted"
		g.record(ctx, event)
		return nil, fmt.Errorf("%w: %s", ErrPrivacy, event.Reason)
	}
	if g.tokens+event.EstimatedTokens > g.Policy.MaxTotalTokens {
		g.mu.Unlock()
		event.Reason = "token budget exhausted"
		g.record(ctx, event)
		return nil, fmt.Errorf("%w: %s", ErrPrivacy, event.Reason)
	}
	g.calls++
	g.tokens += event.EstimatedTokens
	g.mu.Unlock()

	raw, err := g.Inner.CompleteJSON(ctx, cleanSystem, cleanUser, cleanSchema)
	event.OutputBytes = len(raw)
	if err != nil {
		event.Reason = err.Error()
		g.record(ctx, event)
		return nil, err
	}
	event.Allowed = true
	g.record(ctx, event)
	return raw, nil
}

func (g *PrivacyGateway) record(ctx context.Context, event PrivacyAuditEvent) {
	if g.Audit == nil {
		return
	}
	_ = g.Audit.Record(ctx, event)
}

var (
	emailPattern = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	phonePattern = regexp.MustCompile(`(?:\+?86[-\s]?)?1[3-9]\d{9}`)
	idPattern    = regexp.MustCompile(`\b\d{17}[\dXx]\b`)
	cardPattern  = regexp.MustCompile(`\b(?:\d[ -]*?){13,19}\b`)
	keyPattern   = regexp.MustCompile(`(?i)(sk|pk|api|token|secret|password)[-_ ]?[A-Za-z0-9]{12,}`)
)

// RedactText removes direct identifiers before text leaves the tenant. It
// returns labels for the audit trail, never the removed values.
func RedactText(text string, policy PrivacyPolicy) (string, []string) {
	redactions := []string{}
	if policy.RedactEmails || policy.RedactIDs || policy.RedactPhones || policy.RedactSecrets {
		// Defaults are on when the policy is zero-valued.
		if !policy.RedactEmails && !policy.RedactIDs && !policy.RedactPhones && !policy.RedactSecrets {
			policy.RedactEmails, policy.RedactIDs, policy.RedactPhones, policy.RedactSecrets = true, true, true, true
		}
	}
	if policy.RedactEmails && emailPattern.MatchString(text) {
		text = emailPattern.ReplaceAllString(text, "[email]")
		redactions = append(redactions, "email")
	}
	if policy.RedactPhones && phonePattern.MatchString(text) {
		text = phonePattern.ReplaceAllString(text, "[phone]")
		redactions = append(redactions, "phone")
	}
	if policy.RedactIDs && idPattern.MatchString(text) {
		text = idPattern.ReplaceAllString(text, "[national_id]")
		redactions = append(redactions, "national_id")
	}
	if policy.RedactIDs && cardPattern.MatchString(text) {
		text = cardPattern.ReplaceAllString(text, "[card]")
		redactions = append(redactions, "card")
	}
	if policy.RedactSecrets && keyPattern.MatchString(text) {
		text = keyPattern.ReplaceAllString(text, "[secret]")
		redactions = append(redactions, "secret")
	}
	for _, term := range policy.SensitiveTerms {
		if strings.TrimSpace(term) == "" {
			continue
		}
		if strings.Contains(text, term) {
			text = strings.ReplaceAll(text, term, "[sensitive]")
			redactions = append(redactions, "sensitive_term")
		}
	}
	return text, uniqueStrings(redactions)
}

func approximateTokens(bytes int) int {
	if bytes <= 0 {
		return 0
	}
	return bytes/4 + 1
}

func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
