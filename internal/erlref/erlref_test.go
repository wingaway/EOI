package erlref

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"eoi/internal/erl"
)

func testContext() map[string]any {
	return map[string]any{
		"now": "2026-12-01T00:00:00Z",
		"self": map[string]any{
			"amount": 10.0, "status": "open", "flag": true, "name": "Ada",
			"first": "Ada", "last": "Lovelace", "delta": -3.5,
			"tags": []any{"x", "y"}, "optional": nil,
		},
		"actor": map[string]any{"roles": []any{"manager", "auditor"}},
	}
}

func TestReferenceMatchesProductionOnCorpus(t *testing.T) {
	expressions := []string{
		`self.amount > 0`,
		`self.amount >= 10 and self.status == 'open'`,
		`not self.flag`,
		`self.name in ['Ada', 'Bob']`,
		`actor.roles in ['manager', 'admin']`,
		`self.optional is null`,
		`self.optional == null`,
		`len(self.name) > 2`,
		`size(self.tags) == 2`,
		`coalesce(self.missing, 'fallback') == 'fallback'`,
		`contains(self.name, 'ad')`,
		`has(self.tags, 'x')`,
		`starts_with(self.name, 'A')`,
		`ends_with(self.name, 'a')`,
		`abs(self.delta) < 4`,
		`round(self.amount / 3, 2) == 3.33`,
		`min(1, 2, 3) == 1`,
		`max(1, 2, 3) == 3`,
		`now() == '2026-12-01T00:00:00Z'`,
		`today() == '2026-12-01'`,
		`days_between('2026-11-01', '2026-12-01') == 30`,
		`self.first + ' ' + self.last == 'Ada Lovelace'`,
		`self.amount % 2 == 0`,
		`lower(self.name) == 'ada'`,
		`upper(self.name) == 'ADA'`,
		`-self.amount < 0`,
		`not (self.flag and self.amount > 100)`,
		`self.missing.deep is null`,
		`self.amount != 11`,
		`self.status > 'a'`,
		`self.amount / 0 > 0`,
		`self.name + 1 == 'x'`,
		`unknown.root is null`,
		`self.amount >`,
		`len(1) > 0`,
		`nope(1)`,
	}
	for _, expr := range expressions {
		t.Run(expr, func(t *testing.T) {
			want, wantErr := erl.Eval(expr, testContext())
			got, gotErr := Eval(expr, testContext())
			if (wantErr != nil) != (gotErr != nil) {
				t.Fatalf("error mismatch: production=%v reference=%v", wantErr, gotErr)
			}
			if wantErr == nil && want != got {
				t.Fatalf("value mismatch: production=%v reference=%v", want, got)
			}
		})
	}
}

func TestSummarizeCanonicalizesFormatting(t *testing.T) {
	a, err := Summarize(`self.amount > 1 and self.status == 'open'`)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Summarize(`( ( self.amount>1 ) and ( self.status=='open' ) )`)
	if err != nil {
		t.Fatal(err)
	}
	if a.Digest != b.Digest {
		t.Fatalf("digest changed with formatting: %s != %s", a.Digest, b.Digest)
	}
	c, err := Summarize(`self.status == 'open' and self.amount > 1`)
	if err != nil {
		t.Fatal(err)
	}
	if a.Digest == c.Digest {
		t.Fatal("digest must change when conjunction order changes")
	}
	if a.Nodes == 0 || a.Depth == 0 || len(a.Paths) != 2 {
		t.Fatalf("summary = %+v", a)
	}
}

// TestReferenceMatchesProductionOnGeneratedExpressions compares both parsers
// and evaluators over a deterministic grammar. It is deliberately small but
// recursive: the goal is to exercise precedence, short-circuiting, path lookup
// and functions without maintaining a hand-written matrix forever.
func TestReferenceMatchesProductionOnGeneratedExpressions(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 500; i++ {
		expr := genBool(rng, 3)
		want, wantErr := erl.Eval(expr, testContext())
		got, gotErr := Eval(expr, testContext())
		if (wantErr != nil) != (gotErr != nil) {
			t.Fatalf("expression %q: error mismatch production=%v reference=%v", expr, wantErr, gotErr)
		}
		if wantErr == nil && want != got {
			t.Fatalf("expression %q: production=%v reference=%v", expr, want, got)
		}
	}
}

func genBool(rng *rand.Rand, depth int) string {
	if depth <= 0 {
		return genAtom(rng)
	}
	switch rng.Intn(6) {
	case 0:
		return fmt.Sprintf("(%s and %s)", genBool(rng, depth-1), genBool(rng, depth-1))
	case 1:
		return fmt.Sprintf("(%s or %s)", genBool(rng, depth-1), genBool(rng, depth-1))
	case 2:
		return fmt.Sprintf("not (%s)", genBool(rng, depth-1))
	case 3:
		return fmt.Sprintf("%s %s %s", genNumber(rng, depth-1), comparison(rng), genNumber(rng, depth-1))
	case 4:
		return fmt.Sprintf("%s in [%s, %s]", genAtom(rng), genString(rng), genString(rng))
	default:
		return genAtom(rng)
	}
}

func genAtom(rng *rand.Rand) string {
	atoms := []string{
		"self.flag", "not self.flag", "self.optional is null",
		"self.name in ['Ada', 'Bob']", "actor.roles in ['manager', 'admin']",
		"contains(self.name, 'A')", "has(self.tags, 'x')",
		"starts_with(self.name, 'A')", "ends_with(self.name, 'a')",
		"len(self.name) == 3", "size(self.tags) == 2",
		"abs(self.delta) > 1", "coalesce(self.missing, 1) == 1",
		"round(self.amount / 3, 2) == 3.33", "self.amount % 2 == 0",
		"days_between('2026-11-01', '2026-12-01') == 30",
	}
	return atoms[rng.Intn(len(atoms))]
}

func genNumber(rng *rand.Rand, depth int) string {
	if depth <= 0 {
		values := []string{"self.amount", "self.delta", "0", "1", "-2", "3.5", "len(self.name)", "abs(self.delta)"}
		return values[rng.Intn(len(values))]
	}
	switch rng.Intn(3) {
	case 0:
		return fmt.Sprintf("(%s + %s)", genNumber(rng, depth-1), genNumber(rng, depth-1))
	case 1:
		return fmt.Sprintf("(%s * %s)", genNumber(rng, depth-1), genNumber(rng, depth-1))
	default:
		return fmt.Sprintf("min(%s, %s)", genNumber(rng, depth-1), genNumber(rng, depth-1))
	}
}

func genString(rng *rand.Rand) string {
	values := []string{"'Ada'", "'Bob'", "'open'", "self.name", "lower(self.name)", "coalesce(self.missing, 'x')"}
	return values[rng.Intn(len(values))]
}

func comparison(rng *rand.Rand) string {
	ops := []string{"==", "!=", "<", "<=", ">", ">="}
	return ops[rng.Intn(len(ops))]
}

var _ = strings.TrimSpace
