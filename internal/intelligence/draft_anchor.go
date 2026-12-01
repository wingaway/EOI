package intelligence

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode"
)

// deriveDraftAnchor builds the enterprise's vocabulary from its own facts. The
// fallbacks are intentionally neutral (WorkItem/outcome) rather than a fixed
// "Initiative", so a draft without evidence stays honest and a draft with
// evidence differs per enterprise.
func deriveDraftAnchor(u *Understanding) draftAnchor {
	facts := append([]Fact(nil), u.Facts...)
	sort.SliceStable(facts, func(i, j int) bool {
		if facts[i].Confidence != facts[j].Confidence {
			return facts[i].Confidence > facts[j].Confidence
		}
		return facts[i].ID < facts[j].ID
	})
	entity := ""
	for _, domain := range []string{"market_customer_model", "value_creation_model", "business_model", "strategy_model"} {
		for _, fact := range facts {
			if fact.Domain != domain {
				continue
			}
			if candidate := pascalIdentifier(fact.Statement, 2); candidate != "" {
				entity = candidate
				break
			}
		}
		if entity != "" {
			break
		}
	}
	metricName, metricID := "", ""
	for _, fact := range facts {
		if fact.Domain != "performance_evolution_model" {
			continue
		}
		metricName = truncateRunes(fact.Statement, 80)
		if slug := snakeIdentifier(fact.Statement, 2); slug != "" {
			metricID = slug
		}
		break
	}
	goalName := ""
	for _, fact := range facts {
		if fact.Domain == "strategy_model" {
			goalName = truncateRunes(fact.Statement, 80)
			break
		}
	}
	if metricName == "" {
		for _, fact := range facts {
			if fact.Domain == "business_model" || fact.Domain == "value_proposition_model" {
				metricName = truncateRunes(fact.Statement, 80)
				break
			}
		}
	}
	return draftAnchor{Entity: entity, MetricID: metricID, MetricName: metricName, GoalName: goalName}
}

// sanitizeAnchor fills every missing field and enforces identifier-safe names.
func sanitizeAnchor(a draftAnchor) draftAnchor {
	a.Entity = pascalFrom(a.Entity)
	if a.Entity == "" {
		a.Entity = "WorkItem"
	}
	lower := strings.ToLower(a.Entity)
	if a.CapOpen == "" {
		a.CapOpen = lower + ".open"
	}
	if a.CapClose == "" {
		a.CapClose = lower + ".close"
	}
	if a.Open == "" {
		a.Open = "Open" + a.Entity
	}
	if a.Close == "" {
		a.Close = "Close" + a.Entity
	}
	if a.MetricID == "" {
		a.MetricID = lower + ".outcome"
	}
	if a.MetricName == "" {
		a.MetricName = a.Entity + " outcome"
	}
	if a.GoalName == "" {
		a.GoalName = "Activate " + a.Entity
	}
	if a.WorkspaceTitle == "" {
		a.WorkspaceTitle = a.Entity + " workspace"
	}
	a.CapOpen = strings.ToLower(strings.ReplaceAll(a.CapOpen, " ", "."))
	a.CapClose = strings.ToLower(strings.ReplaceAll(a.CapClose, " ", "."))
	a.MetricID = strings.ToLower(strings.ReplaceAll(a.MetricID, " ", "_"))
	return a
}

func pascalFrom(value string) string {
	trimmed := strings.TrimSpace(value)
	// A single ASCII token is already an identifier: preserve its inner
	// capitalization (ClinicVisit must not become Clinicvisit).
	if trimmed != "" {
		single := true
		for _, r := range trimmed {
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
				single = false
				break
			}
		}
		if single {
			runes := []rune(trimmed)
			return strings.ToUpper(string(runes[0])) + string(runes[1:])
		}
	}
	words := asciiWords(value)
	out := ""
	for _, word := range words {
		out += strings.ToUpper(word[:1]) + strings.ToLower(word[1:])
	}
	return out
}

func pascalIdentifier(value string, maxWords int) string {
	return pascalFrom(truncateWords(value, maxWords))
}

func snakeIdentifier(value string, maxWords int) string {
	words := asciiWords(truncateWords(value, maxWords))
	for i := range words {
		words[i] = strings.ToLower(words[i])
	}
	return strings.Join(words, "_")
}

func truncateWords(value string, maxWords int) string {
	words := asciiWords(value)
	if len(words) > maxWords {
		words = words[:maxWords]
	}
	return strings.Join(words, " ")
}

func asciiWords(value string) []string {
	stop := map[string]bool{
		"a": true, "an": true, "the": true, "is": true, "are": true, "and": true, "or": true,
		"to": true, "of": true, "for": true, "with": true, "in": true, "on": true, "by": true,
		"our": true, "we": true, "it": true, "this": true, "that": true, "be": true, "as": true,
	}
	var words []string
	var current []rune
	flush := func() {
		if len(current) == 0 {
			return
		}
		word := strings.ToLower(string(current))
		current = current[:0]
		if stop[word] || len(word) < 2 {
			return
		}
		words = append(words, word)
	}
	for _, r := range value {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			current = append(current, r)
			continue
		}
		flush()
	}
	flush()
	return words
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

// llmDraftProposal is the only shape an LLM may contribute to a draft. Every
// field is sanitized and then compiled like any other package, so a model
// cannot smuggle in an unvalidated model.
type llmDraftProposal struct {
	Entity       string `json:"entity"`
	OpenCommand  string `json:"open_command"`
	CloseCommand string `json:"close_command"`
	Capability   string `json:"capability"`
	MetricID     string `json:"metric_id"`
	MetricName   string `json:"metric_name"`
	Goal         string `json:"goal"`
}

// DraftModelWithLLM lets a model propose the enterprise vocabulary, then runs
// the identical validation path. Any failure falls back to the deterministic
// anchor and records why, so a draft never blocks on an unavailable model.
func DraftModelWithLLM(ctx context.Context, u *Understanding, opts DraftOptions, c JSONCompleter) (*ModelDraft, error) {
	anchor := deriveDraftAnchor(u)
	derivation := "deterministic"
	if c != nil {
		if proposed, err := proposeDraftAnchor(ctx, u, c); err == nil {
			anchor = proposed
			derivation = "llm"
		} else {
			derivation = "deterministic:llm-failed"
		}
	}
	return buildDraft(u, opts, anchor, derivation)
}

func proposeDraftAnchor(ctx context.Context, u *Understanding, c JSONCompleter) (draftAnchor, error) {
	if _, err := GuardSources(u.Sources); err != nil {
		return draftAnchor{}, err
	}
	facts, err := json.Marshal(u.Facts)
	if err != nil {
		return draftAnchor{}, err
	}
	system := "You design a minimal executable enterprise model. Return only JSON. Use short ASCII identifiers. The entity is the business object the enterprise operates on; commands change its state."
	user := fmt.Sprintf("Subject: %s\nFacts:\n%s", u.Subject, string(facts))
	raw, err := c.CompleteJSON(ctx, system, user, `{"entity":"ClinicVisit","open_command":"ConfirmVisit","close_command":"CompleteVisit","capability":"clinic.visit","metric_id":"visit_completion","metric_name":"Visit completion","goal":"Complete visits"}`)
	if err != nil {
		return draftAnchor{}, err
	}
	var proposal llmDraftProposal
	if err := json.Unmarshal(raw, &proposal); err != nil {
		return draftAnchor{}, fmt.Errorf("%w: parse draft proposal: %v", ErrLLM, err)
	}
	anchor := draftAnchor{
		Entity:         pascalFrom(proposal.Entity),
		Open:           pascalFrom(proposal.OpenCommand),
		Close:          pascalFrom(proposal.CloseCommand),
		CapOpen:        strings.ToLower(strings.TrimSpace(proposal.Capability)),
		CapClose:       strings.ToLower(strings.TrimSpace(proposal.Capability)) + ".close",
		MetricID:       strings.ToLower(strings.TrimSpace(proposal.MetricID)),
		MetricName:     strings.TrimSpace(proposal.MetricName),
		GoalName:       strings.TrimSpace(proposal.Goal),
		WorkspaceTitle: strings.TrimSpace(proposal.Entity) + " workspace",
	}
	if anchor.Entity == "" || anchor.Open == "" || len(anchor.CapOpen) < 3 {
		return draftAnchor{}, fmt.Errorf("%w: incomplete draft proposal", ErrLLM)
	}
	if anchor.Close == "" {
		anchor.Close = "Close" + anchor.Entity
	}
	return sanitizeAnchor(anchor), nil
}
