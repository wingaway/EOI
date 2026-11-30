// Package risk turns declared command risk into a deterministic risk class.
// It is not a probabilistic scoring model: the same facts always produce the
// same class, and a caller may never under-declare risk below the computed one.
package risk

import (
	"fmt"
	"strings"
)

const (
	R1 = "R1"
	R2 = "R2"
	R3 = "R3"
	R4 = "R4"
	R5 = "R5"
)

type Assessment struct {
	Base             string
	Class            string
	RequiresApproval bool
	Reasons          []string
}

// Classify combines the model-declared base risk with concrete execution facts.
// Amount is in minor currency units. DataClasses are model classifications.
func Classify(base string, amountCents int64, actorKind string, dataClasses []string, requiresApproval bool) Assessment {
	base = normalize(base)
	class := base
	reasons := []string{}
	raise := func(level, reason string) {
		if rank(level) > rank(class) {
			class = level
			reasons = append(reasons, reason)
		}
	}
	if amountCents >= 10_000_000 {
		raise(R5, "amount >= 100,000.00")
	} else if amountCents >= 1_000_000 {
		raise(R4, "amount >= 10,000.00")
	} else if amountCents >= 100_000 {
		raise(R3, "amount >= 1,000.00")
	}
	if strings.EqualFold(actorKind, "agent") || strings.EqualFold(actorKind, "ai") {
		raise(next(class), "non-human actor")
	}
	for _, dc := range dataClasses {
		switch strings.ToLower(strings.TrimSpace(dc)) {
		case "restricted", "secret", "pii", "phi", "financial":
			raise(R4, "restricted data class "+dc)
		}
	}
	if requiresApproval && rank(class) < rank(R3) {
		raise(R3, "command requires approval")
	}
	return Assessment{Base: base, Class: class, RequiresApproval: requiresApproval || rank(class) >= rank(R3), Reasons: reasons}
}

func normalize(r string) string {
	switch strings.ToUpper(strings.TrimSpace(r)) {
	case R5:
		return R5
	case R4:
		return R4
	case R3:
		return R3
	case R2:
		return R2
	case R1:
		return R1
	default:
		return R1
	}
}

func rank(r string) int {
	switch normalize(r) {
	case R5:
		return 5
	case R4:
		return 4
	case R3:
		return 3
	case R2:
		return 2
	default:
		return 1
	}
}

func next(r string) string {
	switch normalize(r) {
	case R1:
		return R2
	case R2:
		return R3
	case R3:
		return R4
	case R4, R5:
		return R5
	default:
		return R2
	}
}

// AtLeast reports whether declared is at or above required.
func AtLeast(declared, required string) bool { return rank(declared) >= rank(required) }

func (a Assessment) String() string {
	return fmt.Sprintf("%s (base %s)", a.Class, a.Base)
}
