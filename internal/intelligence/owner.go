package intelligence

import (
	"errors"
	"strings"
)

var ErrAccountableOwner = errors.New("accountable owner is required")

// ValidateAccountableOwner enforces that AI proposals and model drafts point
// to a natural person. An agent, bot, service or LLM can never be the final
// responsible subject, even when it initiated the work.
func ValidateAccountableOwner(raw string) error {
	owner := strings.TrimSpace(raw)
	if owner == "" {
		return ErrAccountableOwner
	}
	lower := strings.ToLower(owner)
	for _, prefix := range []string{"agent:", "bot:", "service:", "system:", "llm:"} {
		if strings.HasPrefix(lower, prefix) {
			return errors.New("accountable owner must be a natural person, not an agent or service")
		}
	}
	if strings.HasPrefix(lower, "human:") {
		if strings.TrimSpace(owner[len("human:"):]) == "" {
			return errors.New("human owner id is empty")
		}
		return nil
	}
	if strings.Contains(lower, ":") {
		return errors.New("accountable owner must use human:<id> or a plain person id")
	}
	return nil
}
