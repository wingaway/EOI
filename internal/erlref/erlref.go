// Package erlref is an independent reference implementation of the EOI rule
// expression language. It shares no parser or evaluator code with
// internal/erl; the two implementations are kept honest by differential tests.
// It exists to make the semantic closure checkable rather than asserted.
package erlref

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Value is the reference value space. The production evaluator uses the same
// Go representations so results can be compared without a lossy conversion.
type Value = any

// Summary is a stable, source-independent description of an expression. Two
// expressions with the same digest must have the same AST, which lets model
// evolution detect semantic drift even when formatting changes.
type Summary struct {
	Digest    string   `json:"digest"`
	Canonical string   `json:"canonical"`
	Nodes     int      `json:"nodes"`
	Depth     int      `json:"depth"`
	Functions []string `json:"functions,omitempty"`
	Paths     []string `json:"paths,omitempty"`
}

// Validate parses and arity-checks an expression.
func Validate(expr string) error {
	_, err := parse(expr)
	return err
}

// Eval parses and evaluates an expression. Any parse, type or missing-root
// error is returned to the caller; rule callers treat errors as denial.
func Eval(expr string, ctx map[string]any) (bool, error) {
	value, err := EvalValue(expr, ctx)
	if err != nil {
		return false, err
	}
	b, ok := value.(bool)
	if !ok {
		return false, fmt.Errorf("erlref: expression %q is not boolean", expr)
	}
	return b, nil
}

// EvalValue evaluates and returns the raw value. It is used by the
// differential harness to compare function results, not just predicates.
func EvalValue(expr string, ctx map[string]any) (Value, error) {
	ast, err := parse(expr)
	if err != nil {
		return nil, err
	}
	return eval(ast, ctx)
}

// Summarize returns a canonical description and a SHA-256 digest.
func Summarize(expr string) (Summary, error) {
	ast, err := parse(expr)
	if err != nil {
		return Summary{}, err
	}
	canonical := canonical(ast)
	sum := sha256.Sum256([]byte(canonical))
	functions := map[string]bool{}
	paths := map[string]bool{}
	collect(ast, functions, paths)
	return Summary{
		Digest:    hex.EncodeToString(sum[:]),
		Canonical: canonical,
		Nodes:     count(ast),
		Depth:     depth(ast),
		Functions: sortedKeys(functions),
		Paths:     sortedKeys(paths),
	}, nil
}

type tokenKind int

const (
	tokEOF tokenKind = iota
	tokIdent
	tokNumber
	tokString
	tokBool
	tokNull
	tokPunct
	tokOp
)

type token struct {
	kind tokenKind
	text string
}

func lex(input string) ([]token, error) {
	var out []token
	for i := 0; i < len(input); {
		c := input[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '(' || c == ')' || c == '[' || c == ']' || c == ',' || c == '.':
			out = append(out, token{tokPunct, string(c)})
			i++
		case c == '+' || c == '-' || c == '*' || c == '/' || c == '%':
			out = append(out, token{tokOp, string(c)})
			i++
		case c == '\'' || c == '"':
			value, next, err := lexString(input, i)
			if err != nil {
				return nil, err
			}
			out = append(out, token{tokString, value})
			i = next
		case c >= '0' && c <= '9':
			j := i
			for j < len(input) && (input[j] >= '0' && input[j] <= '9' || input[j] == '.') {
				j++
			}
			out = append(out, token{tokNumber, input[i:j]})
			i = j
		case identStart(c):
			j := i
			for j < len(input) && identPart(input[j]) {
				j++
			}
			word := input[i:j]
			switch word {
			case "true", "false":
				out = append(out, token{tokBool, word})
			case "null":
				out = append(out, token{tokNull, word})
			case "and", "or", "not", "in", "is":
				out = append(out, token{tokOp, word})
			default:
				out = append(out, token{tokIdent, word})
			}
			i = j
		case c == '=' || c == '!' || c == '<' || c == '>':
			j := i + 1
			if j < len(input) && input[j] == '=' {
				j++
			}
			op := input[i:j]
			if op == "=" {
				op = "=="
			}
			out = append(out, token{tokOp, op})
			i = j
		default:
			return nil, fmt.Errorf("erlref: invalid character %q", string(c))
		}
	}
	return append(out, token{tokEOF, ""}), nil
}

func lexString(input string, start int) (string, int, error) {
	quote := input[start]
	var b strings.Builder
	for i := start + 1; i < len(input); i++ {
		switch input[i] {
		case quote:
			return b.String(), i + 1, nil
		case '\\':
			if i+1 >= len(input) {
				return "", 0, fmt.Errorf("erlref: unterminated escape")
			}
			i++
			switch input[i] {
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			default:
				b.WriteByte(input[i])
			}
		default:
			b.WriteByte(input[i])
		}
	}
	return "", 0, fmt.Errorf("erlref: unterminated string")
}

func identStart(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func identPart(c byte) bool {
	return identStart(c) || c >= '0' && c <= '9'
}

type expr interface{}

type literal struct{ value Value }
type path struct{ parts []string }
type listExpr struct{ items []expr }
type unary struct {
	op string
	x  expr
}
type binary struct {
	op          string
	left, right expr
}
type compare struct {
	op          string
	left, right expr
}
type membership struct{ item, list expr }
type nullTest struct{ x expr }
type call struct {
	name string
	args []expr
}

type parser struct {
	tokens []token
	pos    int
}

func parse(input string) (expr, error) {
	tokens, err := lex(input)
	if err != nil {
		return nil, err
	}
	p := &parser{tokens: tokens}
	out, err := p.parseOr()
	if err != nil {
		return nil, err
	}
	if p.peek().kind != tokEOF {
		return nil, fmt.Errorf("erlref: unexpected token %q", p.peek().text)
	}
	return out, nil
}

func (p *parser) peek() token { return p.tokens[p.pos] }
func (p *parser) take() token {
	t := p.tokens[p.pos]
	if p.pos < len(p.tokens)-1 {
		p.pos++
	}
	return t
}
func (p *parser) match(kind tokenKind, text string) bool {
	if p.peek().kind == kind && (text == "" || p.peek().text == text) {
		p.take()
		return true
	}
	return false
}

func (p *parser) parseOr() (expr, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == tokOp && p.peek().text == "or" {
		p.take()
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		left = binary{op: "or", left: left, right: right}
	}
	return left, nil
}

func (p *parser) parseAnd() (expr, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == tokOp && p.peek().text == "and" {
		p.take()
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		left = binary{op: "and", left: left, right: right}
	}
	return left, nil
}

func (p *parser) parseUnary() (expr, error) {
	if p.peek().kind == tokOp && (p.peek().text == "not" || p.peek().text == "-") {
		op := p.take().text
		x, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return unary{op: op, x: x}, nil
	}
	return p.parseCompare()
}

func (p *parser) parseCompare() (expr, error) {
	left, err := p.parseAdd()
	if err != nil {
		return nil, err
	}
	if p.peek().kind != tokOp {
		return left, nil
	}
	switch p.peek().text {
	case "in":
		p.take()
		list, err := p.parseAdd()
		if err != nil {
			return nil, err
		}
		return membership{item: left, list: list}, nil
	case "is":
		p.take()
		if !p.match(tokNull, "") {
			return nil, fmt.Errorf("erlref: expected null after is")
		}
		return nullTest{x: left}, nil
	case "==", "!=", ">", ">=", "<", "<=":
		op := p.take().text
		right, err := p.parseAdd()
		if err != nil {
			return nil, err
		}
		return compare{op: op, left: left, right: right}, nil
	}
	return left, nil
}

func (p *parser) parseAdd() (expr, error) {
	left, err := p.parseMul()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == tokOp && (p.peek().text == "+" || p.peek().text == "-") {
		op := p.take().text
		right, err := p.parseMul()
		if err != nil {
			return nil, err
		}
		left = binary{op: op, left: left, right: right}
	}
	return left, nil
}

func (p *parser) parseMul() (expr, error) {
	left, err := p.parseUnaryNoCompare()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == tokOp && (p.peek().text == "*" || p.peek().text == "/" || p.peek().text == "%") {
		op := p.take().text
		right, err := p.parseUnaryNoCompare()
		if err != nil {
			return nil, err
		}
		left = binary{op: op, left: left, right: right}
	}
	return left, nil
}

func (p *parser) parseUnaryNoCompare() (expr, error) {
	if p.peek().kind == tokOp && (p.peek().text == "not" || p.peek().text == "-") {
		op := p.take().text
		x, err := p.parseUnaryNoCompare()
		if err != nil {
			return nil, err
		}
		return unary{op: op, x: x}, nil
	}
	return p.parsePrimary()
}

func (p *parser) parsePrimary() (expr, error) {
	t := p.peek()
	switch t.kind {
	case tokPunct:
		if t.text == "[" {
			p.take()
			var items []expr
			if !p.match(tokPunct, "]") {
				for {
					item, err := p.parseOr()
					if err != nil {
						return nil, err
					}
					items = append(items, item)
					if p.match(tokPunct, "]") {
						break
					}
					if !p.match(tokPunct, ",") {
						return nil, fmt.Errorf("erlref: expected , or ] in list")
					}
				}
			}
			return listExpr{items: items}, nil
		}
		if t.text != "(" {
			return nil, fmt.Errorf("erlref: unexpected token %q", t.text)
		}
		p.take()
		inner, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		if !p.match(tokPunct, ")") {
			return nil, fmt.Errorf("erlref: expected )")
		}
		return inner, nil
	case tokString:
		p.take()
		return literal{value: t.text}, nil
	case tokNumber:
		p.take()
		n, err := strconv.ParseFloat(t.text, 64)
		if err != nil {
			return nil, fmt.Errorf("erlref: invalid number %q", t.text)
		}
		return literal{value: n}, nil
	case tokBool:
		p.take()
		return literal{value: t.text == "true"}, nil
	case tokNull:
		p.take()
		return literal{value: nil}, nil
	case tokIdent:
		p.take()
		if p.match(tokPunct, "(") {
			args, err := p.parseArgs()
			if err != nil {
				return nil, err
			}
			if err := checkArity(t.text, len(args)); err != nil {
				return nil, err
			}
			return call{name: t.text, args: args}, nil
		}
		parts := []string{t.text}
		for p.match(tokPunct, ".") {
			if p.peek().kind != tokIdent {
				return nil, fmt.Errorf("erlref: expected path segment")
			}
			parts = append(parts, p.take().text)
		}
		return path{parts: parts}, nil
	default:
		return nil, fmt.Errorf("erlref: unexpected token %q", t.text)
	}
}

func (p *parser) parseArgs() ([]expr, error) {
	var args []expr
	if p.match(tokPunct, ")") {
		return args, nil
	}
	for {
		arg, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		args = append(args, arg)
		if p.match(tokPunct, ")") {
			return args, nil
		}
		if !p.match(tokPunct, ",") {
			return nil, fmt.Errorf("erlref: expected , or ) in function call")
		}
	}
}

type arity struct{ min, max int }

var functions = map[string]arity{
	"len": {1, 1}, "size": {1, 1}, "lower": {1, 1}, "upper": {1, 1},
	"contains": {2, 2}, "has": {2, 2}, "starts_with": {2, 2}, "ends_with": {2, 2},
	"abs": {1, 1}, "round": {1, 2}, "min": {2, 8}, "max": {2, 8},
	"coalesce": {1, 8}, "now": {0, 0}, "today": {0, 0}, "days_between": {2, 2},
}

func checkArity(name string, n int) error {
	spec, ok := functions[name]
	if !ok {
		return fmt.Errorf("erlref: unknown function %s", name)
	}
	if n < spec.min || n > spec.max {
		return fmt.Errorf("erlref: function %s expects %d..%d arguments", name, spec.min, spec.max)
	}
	return nil
}

func eval(e expr, ctx map[string]any) (Value, error) {
	switch n := e.(type) {
	case literal:
		return n.value, nil
	case path:
		return lookup(n.parts, ctx)
	case listExpr:
		out := make([]any, 0, len(n.items))
		for _, item := range n.items {
			v, err := eval(item, ctx)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	case unary:
		v, err := eval(n.x, ctx)
		if err != nil {
			return nil, err
		}
		if n.op == "not" {
			b, ok := v.(bool)
			if !ok {
				return nil, fmt.Errorf("erlref: not requires boolean")
			}
			return !b, nil
		}
		f, ok := numeric(v)
		if !ok {
			return nil, fmt.Errorf("erlref: unary - requires number")
		}
		return -f, nil
	case binary:
		return evalBinary(n, ctx)
	case compare:
		left, err := eval(n.left, ctx)
		if err != nil {
			return nil, err
		}
		right, err := eval(n.right, ctx)
		if err != nil {
			return nil, err
		}
		return compareValues(n.op, left, right)
	case membership:
		item, err := eval(n.item, ctx)
		if err != nil {
			return nil, err
		}
		list, err := eval(n.list, ctx)
		if err != nil {
			return nil, err
		}
		items, ok := list.([]any)
		if !ok {
			return nil, fmt.Errorf("erlref: in requires a list")
		}
		if set, ok := item.([]any); ok {
			for _, candidate := range set {
				for _, member := range items {
					if same(candidate, member) {
						return true, nil
					}
				}
			}
			return false, nil
		}
		for _, member := range items {
			if same(item, member) {
				return true, nil
			}
		}
		return false, nil
	case nullTest:
		v, err := eval(n.x, ctx)
		if err != nil {
			return nil, err
		}
		return v == nil, nil
	case call:
		return callFunction(n, ctx)
	default:
		return nil, fmt.Errorf("erlref: unknown expression")
	}
}

func evalBinary(n binary, ctx map[string]any) (Value, error) {
	left, err := eval(n.left, ctx)
	if err != nil {
		return nil, err
	}
	if n.op == "and" || n.op == "or" {
		lb, ok := left.(bool)
		if !ok {
			return nil, fmt.Errorf("erlref: %s requires boolean", n.op)
		}
		if n.op == "and" && !lb {
			return false, nil
		}
		if n.op == "or" && lb {
			return true, nil
		}
		right, err := eval(n.right, ctx)
		if err != nil {
			return nil, err
		}
		rb, ok := right.(bool)
		if !ok {
			return nil, fmt.Errorf("erlref: %s requires boolean", n.op)
		}
		return rb, nil
	}
	right, err := eval(n.right, ctx)
	if err != nil {
		return nil, err
	}
	return arithmetic(n.op, left, right)
}

func arithmetic(op string, left, right Value) (Value, error) {
	if op == "+" {
		if a, ok := left.(string); ok {
			if b, ok := right.(string); ok {
				return a + b, nil
			}
		}
	}
	a, aok := numeric(left)
	b, bok := numeric(right)
	if !aok || !bok {
		return nil, fmt.Errorf("erlref: arithmetic %s requires numbers", op)
	}
	switch op {
	case "+":
		return a + b, nil
	case "-":
		return a - b, nil
	case "*":
		return a * b, nil
	case "/":
		if b == 0 {
			return nil, fmt.Errorf("erlref: division by zero")
		}
		return a / b, nil
	case "%":
		if b == 0 {
			return nil, fmt.Errorf("erlref: modulo by zero")
		}
		return math.Mod(a, b), nil
	default:
		return nil, fmt.Errorf("erlref: unknown arithmetic operator %s", op)
	}
}

func callFunction(n call, ctx map[string]any) (Value, error) {
	values := make([]Value, 0, len(n.args))
	for _, arg := range n.args {
		v, err := eval(arg, ctx)
		if err != nil {
			return nil, err
		}
		values = append(values, v)
	}
	switch n.name {
	case "len", "size":
		switch v := values[0].(type) {
		case string:
			return float64(len([]rune(v))), nil
		case []any:
			return float64(len(v)), nil
		default:
			return nil, fmt.Errorf("erlref: %s requires string or list", n.name)
		}
	case "lower", "upper":
		s, ok := values[0].(string)
		if !ok {
			return nil, fmt.Errorf("erlref: %s requires string", n.name)
		}
		if n.name == "lower" {
			return strings.ToLower(s), nil
		}
		return strings.ToUpper(s), nil
	case "contains", "has":
		switch v := values[0].(type) {
		case string:
			needle, ok := values[1].(string)
			if !ok {
				return nil, fmt.Errorf("erlref: contains(string) requires string needle")
			}
			return strings.Contains(v, needle), nil
		case []any:
			for _, item := range v {
				if same(item, values[1]) {
					return true, nil
				}
			}
			return false, nil
		default:
			return nil, fmt.Errorf("erlref: contains requires string or list")
		}
	case "starts_with", "ends_with":
		s, ok := values[0].(string)
		sub, ok2 := values[1].(string)
		if !ok || !ok2 {
			return nil, fmt.Errorf("erlref: %s requires strings", n.name)
		}
		if n.name == "starts_with" {
			return strings.HasPrefix(s, sub), nil
		}
		return strings.HasSuffix(s, sub), nil
	case "abs":
		f, ok := numeric(values[0])
		if !ok {
			return nil, fmt.Errorf("erlref: abs requires number")
		}
		return math.Abs(f), nil
	case "round":
		f, ok := numeric(values[0])
		if !ok {
			return nil, fmt.Errorf("erlref: round requires number")
		}
		digits := 0
		if len(values) == 2 {
			d, ok := numeric(values[1])
			if !ok {
				return nil, fmt.Errorf("erlref: round digits must be number")
			}
			digits = int(d)
			if digits < 0 || digits > 10 {
				return nil, fmt.Errorf("erlref: round digits out of range")
			}
		}
		scale := math.Pow10(digits)
		return math.Round(f*scale) / scale, nil
	case "min", "max":
		out, ok := numeric(values[0])
		if !ok {
			return nil, fmt.Errorf("erlref: %s requires numbers", n.name)
		}
		for _, v := range values[1:] {
			f, ok := numeric(v)
			if !ok {
				return nil, fmt.Errorf("erlref: %s requires numbers", n.name)
			}
			if n.name == "min" && f < out {
				out = f
			}
			if n.name == "max" && f > out {
				out = f
			}
		}
		return out, nil
	case "coalesce":
		for _, v := range values {
			if v != nil {
				return v, nil
			}
		}
		return nil, nil
	case "now":
		return now(ctx).Format(time.RFC3339), nil
	case "today":
		return now(ctx).Format("2006-01-02"), nil
	case "days_between":
		a, err := timestamp(values[0])
		if err != nil {
			return nil, fmt.Errorf("erlref: days_between start: %w", err)
		}
		b, err := timestamp(values[1])
		if err != nil {
			return nil, fmt.Errorf("erlref: days_between end: %w", err)
		}
		return b.Sub(a).Hours() / 24, nil
	default:
		return nil, fmt.Errorf("erlref: unknown function %s", n.name)
	}
}

func now(ctx map[string]any) time.Time {
	if value, ok := ctx["now"]; ok {
		if t, err := timestamp(value); err == nil {
			return t
		}
	}
	return time.Now().UTC()
}

func timestamp(v Value) (time.Time, error) {
	switch x := v.(type) {
	case time.Time:
		return x.UTC(), nil
	case string:
		for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02"} {
			if t, err := time.Parse(layout, x); err == nil {
				return t.UTC(), nil
			}
		}
		return time.Time{}, fmt.Errorf("invalid time %q", x)
	default:
		return time.Time{}, fmt.Errorf("time must be string or time.Time")
	}
}

func lookup(parts []string, ctx map[string]any) (Value, error) {
	if len(parts) == 0 {
		return nil, fmt.Errorf("erlref: empty path")
	}
	current, ok := ctx[parts[0]]
	if !ok {
		return nil, fmt.Errorf("erlref: unknown root %q", parts[0])
	}
	for _, part := range parts[1:] {
		switch node := current.(type) {
		case map[string]any:
			current, ok = node[part]
			if !ok {
				return nil, nil
			}
		case map[string]string:
			value, found := node[part]
			if !found {
				return nil, nil
			}
			current = value
		default:
			return nil, nil
		}
	}
	return current, nil
}

func compareValues(op string, left, right Value) (bool, error) {
	if left == nil || right == nil {
		return false, nil
	}
	switch op {
	case "==":
		return same(left, right), nil
	case "!=":
		return !same(left, right), nil
	}
	if a, ok := numeric(left); ok {
		if b, ok := numeric(right); ok {
			return ordered(op, a, b)
		}
	}
	if a, ok := left.(string); ok {
		if b, ok := right.(string); ok {
			return ordered(op, a, b)
		}
	}
	return false, fmt.Errorf("erlref: cannot compare %T %s %T", left, op, right)
}

func ordered[T int | float64 | string](op string, a, b T) (bool, error) {
	switch op {
	case ">":
		return a > b, nil
	case ">=":
		return a >= b, nil
	case "<":
		return a < b, nil
	case "<=":
		return a <= b, nil
	default:
		return false, fmt.Errorf("erlref: unknown comparison %s", op)
	}
}

func numeric(v Value) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int32:
		return float64(x), true
	case int64:
		return float64(x), true
	case uint:
		return float64(x), true
	case uint64:
		return float64(x), true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	default:
		return math.NaN(), false
	}
}

func same(a, b Value) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if af, ok := numeric(a); ok {
		if bf, ok := numeric(b); ok {
			return math.Abs(af-bf) < 1e-9
		}
	}
	switch x := a.(type) {
	case string:
		y, ok := b.(string)
		return ok && x == y
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !same(x[i], y[i]) {
				return false
			}
		}
		return true
	default:
		return fmt.Sprint(a) == fmt.Sprint(b)
	}
}

func canonical(e expr) string {
	switch n := e.(type) {
	case literal:
		switch v := n.value.(type) {
		case nil:
			return "null"
		case string:
			return strconv.Quote(v)
		case bool:
			return strconv.FormatBool(v)
		default:
			return fmt.Sprintf("%v", v)
		}
	case path:
		return strings.Join(n.parts, ".")
	case listExpr:
		parts := make([]string, len(n.items))
		for i, item := range n.items {
			parts[i] = canonical(item)
		}
		return "[" + strings.Join(parts, ",") + "]"
	case unary:
		return "(" + n.op + " " + canonical(n.x) + ")"
	case binary:
		return "(" + canonical(n.left) + " " + n.op + " " + canonical(n.right) + ")"
	case compare:
		return "(" + canonical(n.left) + " " + n.op + " " + canonical(n.right) + ")"
	case membership:
		return "(in " + canonical(n.item) + " " + canonical(n.list) + ")"
	case nullTest:
		return "(is-null " + canonical(n.x) + ")"
	case call:
		parts := make([]string, len(n.args))
		for i, arg := range n.args {
			parts[i] = canonical(arg)
		}
		return n.name + "(" + strings.Join(parts, ",") + ")"
	default:
		return "?"
	}
}

func collect(e expr, functions, paths map[string]bool) {
	switch n := e.(type) {
	case path:
		paths[strings.Join(n.parts, ".")] = true
	case listExpr:
		for _, item := range n.items {
			collect(item, functions, paths)
		}
	case unary:
		collect(n.x, functions, paths)
	case binary:
		collect(n.left, functions, paths)
		collect(n.right, functions, paths)
	case compare:
		collect(n.left, functions, paths)
		collect(n.right, functions, paths)
	case membership:
		collect(n.item, functions, paths)
		collect(n.list, functions, paths)
	case nullTest:
		collect(n.x, functions, paths)
	case call:
		functions[n.name] = true
		for _, arg := range n.args {
			collect(arg, functions, paths)
		}
	}
}

func sortedKeys(set map[string]bool) []string {
	if len(set) == 0 {
		return nil
	}
	out := make([]string, 0, len(set))
	for key := range set {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

func count(e expr) int {
	switch n := e.(type) {
	case literal, path:
		return 1
	case listExpr:
		total := 1
		for _, item := range n.items {
			total += count(item)
		}
		return total
	case unary:
		return 1 + count(n.x)
	case binary:
		return 1 + count(n.left) + count(n.right)
	case compare:
		return 1 + count(n.left) + count(n.right)
	case membership:
		return 1 + count(n.item) + count(n.list)
	case nullTest:
		return 1 + count(n.x)
	case call:
		total := 1
		for _, arg := range n.args {
			total += count(arg)
		}
		return total
	default:
		return 0
	}
}

func depth(e expr) int {
	switch n := e.(type) {
	case literal, path:
		return 1
	case listExpr:
		max := 0
		for _, item := range n.items {
			if d := depth(item); d > max {
				max = d
			}
		}
		return 1 + max
	case unary:
		return 1 + depth(n.x)
	case binary:
		return 1 + maxInt(depth(n.left), depth(n.right))
	case compare:
		return 1 + maxInt(depth(n.left), depth(n.right))
	case membership:
		return 1 + maxInt(depth(n.item), depth(n.list))
	case nullTest:
		return 1 + depth(n.x)
	case call:
		max := 0
		for _, arg := range n.args {
			if d := depth(arg); d > max {
				max = d
			}
		}
		return 1 + max
	default:
		return 0
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
