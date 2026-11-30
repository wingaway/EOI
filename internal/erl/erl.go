// Package erl implements the restricted EOI Rule Language subset used by the
// deterministic runtime. It intentionally supports only side-effect-free
// expressions: paths, literals, comparisons, and/or/not, in, and is null.
package erl

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Eval parses and evaluates an ERL/1.0 expression against a context. Unknown
// paths or type errors return an error; callers must treat errors as deny.
func Eval(expr string, ctx map[string]any) (bool, error) {
	ast, err := parseOnly(expr)
	if err != nil {
		return false, err
	}
	v, err := eval(ast, ctx)
	if err != nil {
		return false, err
	}
	b, ok := v.(bool)
	if !ok {
		return false, fmt.Errorf("erl: expression %q is not boolean", expr)
	}
	return b, nil
}

// Validate parses an expression without evaluating it. It is used by the
// compiler so malformed rules never reach production.
func Validate(expr string) error {
	ast, err := parseOnly(expr)
	if err != nil {
		return err
	}
	return validateNode(ast)
}

func validateNode(n node) error {
	switch x := n.(type) {
	case litNode, pathNode:
		return nil
	case listNode:
		for _, item := range x.items {
			if err := validateNode(item); err != nil {
				return err
			}
		}
		return nil
	case unaryNode:
		return validateNode(x.x)
	case negNode:
		return validateNode(x.x)
	case binaryNode:
		if err := validateNode(x.left); err != nil {
			return err
		}
		return validateNode(x.right)
	case compareNode:
		if err := validateNode(x.left); err != nil {
			return err
		}
		return validateNode(x.right)
	case arithNode:
		if err := validateNode(x.left); err != nil {
			return err
		}
		return validateNode(x.right)
	case inNode:
		if err := validateNode(x.left); err != nil {
			return err
		}
		return validateNode(x.list)
	case isNullNode:
		return validateNode(x.x)
	case callNode:
		spec, ok := functionArity[x.name]
		if !ok {
			return fmt.Errorf("erl: unknown function %s", x.name)
		}
		if len(x.args) < spec.min || len(x.args) > spec.max {
			return fmt.Errorf("erl: function %s expects %d..%d arguments", x.name, spec.min, spec.max)
		}
		for _, arg := range x.args {
			if err := validateNode(arg); err != nil {
				return err
			}
		}
		return nil
	default:
		return fmt.Errorf("erl: unknown node")
	}
}

func parseOnly(expr string) (node, error) {
	p := &parser{lex: lex(expr)}
	ast, err := p.parseOr()
	if err != nil {
		return nil, err
	}
	if p.peek().kind != tokEOF {
		return nil, fmt.Errorf("erl: unexpected token %q", p.peek().text)
	}
	return ast, nil
}

type tokenKind int

const (
	tokEOF tokenKind = iota
	tokIdent
	tokString
	tokNumber
	tokBool
	tokNull
	tokLParen
	tokRParen
	tokLBracket
	tokRBracket
	tokComma
	tokDot
	tokOp
)

type token struct {
	kind tokenKind
	text string
}

func lex(s string) []token {
	out := []token{}
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case unicode.IsSpace(rune(c)):
			i++
		case c == '(':
			out = append(out, token{tokLParen, "("})
			i++
		case c == ')':
			out = append(out, token{tokRParen, ")"})
			i++
		case c == '[':
			out = append(out, token{tokLBracket, "["})
			i++
		case c == ']':
			out = append(out, token{tokRBracket, "]"})
			i++
		case c == ',':
			out = append(out, token{tokComma, ","})
			i++
		case c == '.':
			out = append(out, token{tokDot, "."})
			i++
		case c == '+' || c == '-' || c == '*' || c == '/' || c == '%':
			out = append(out, token{tokOp, string(c)})
			i++
		case c == '\'' || c == '"':
			quote := c
			i++
			var b strings.Builder
			for i < len(s) && s[i] != quote {
				if s[i] == '\\' && i+1 < len(s) {
					i++
					switch s[i] {
					case 'n':
						b.WriteByte('\n')
					case 'r':
						b.WriteByte('\r')
					case 't':
						b.WriteByte('\t')
					default:
						b.WriteByte(s[i])
					}
					i++
					continue
				}
				b.WriteByte(s[i])
				i++
			}
			if i >= len(s) {
				out = append(out, token{tokEOF, "unterminated string"})
				return out
			}
			i++
			out = append(out, token{tokString, b.String()})
		case c >= '0' && c <= '9':
			j := i
			for j < len(s) && (s[j] >= '0' && s[j] <= '9' || s[j] == '.') {
				j++
			}
			out = append(out, token{tokNumber, s[i:j]})
			i = j
		case isIdentStart(c):
			j := i
			for j < len(s) && isIdentPart(s[j]) {
				j++
			}
			word := s[i:j]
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
			if j < len(s) && s[j] == '=' {
				j++
			}
			op := s[i:j]
			if op == "=" {
				op = "=="
			}
			out = append(out, token{tokOp, op})
			i = j
		default:
			out = append(out, token{tokEOF, "invalid character " + string(c)})
			return out
		}
	}
	out = append(out, token{tokEOF, ""})
	return out
}

func isIdentStart(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isIdentPart(c byte) bool {
	return isIdentStart(c) || c >= '0' && c <= '9'
}

type node interface{}

type litNode struct{ value any }
type pathNode struct{ parts []string }
type listNode struct{ items []node }
type unaryNode struct {
	op string
	x  node
}
type binaryNode struct {
	op    string
	left  node
	right node
}
type compareNode struct {
	op    string
	left  node
	right node
}
type inNode struct {
	left node
	list node
}
type isNullNode struct{ x node }
type callNode struct {
	name string
	args []node
}
type arithNode struct {
	op    string
	left  node
	right node
}
type negNode struct{ x node }

type parser struct {
	lex []token
	pos int
}

func (p *parser) peek() token { return p.lex[p.pos] }
func (p *parser) next() token {
	t := p.lex[p.pos]
	if p.pos < len(p.lex)-1 {
		p.pos++
	}
	return t
}
func (p *parser) accept(k tokenKind, text string) bool {
	if p.peek().kind == k && (text == "" || p.peek().text == text) {
		p.next()
		return true
	}
	return false
}

func (p *parser) parseOr() (node, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == tokOp && p.peek().text == "or" {
		p.next()
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		left = binaryNode{op: "or", left: left, right: right}
	}
	return left, nil
}

func (p *parser) parseAnd() (node, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == tokOp && p.peek().text == "and" {
		p.next()
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		left = binaryNode{op: "and", left: left, right: right}
	}
	return left, nil
}

func (p *parser) parseUnary() (node, error) {
	if p.peek().kind == tokOp && p.peek().text == "not" {
		p.next()
		x, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return unaryNode{op: "not", x: x}, nil
	}
	if p.peek().kind == tokOp && p.peek().text == "-" {
		p.next()
		x, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return negNode{x: x}, nil
	}
	return p.parseComparison()
}

func (p *parser) parseComparison() (node, error) {
	left, err := p.parseAdd()
	if err != nil {
		return nil, err
	}
	if p.peek().kind == tokOp {
		switch p.peek().text {
		case "in":
			p.next()
			list, err := p.parseAdd()
			if err != nil {
				return nil, err
			}
			return inNode{left: left, list: list}, nil
		case "is":
			p.next()
			if !p.accept(tokNull, "") {
				return nil, fmt.Errorf("erl: expected null after is")
			}
			return isNullNode{x: left}, nil
		case "==", "!=", ">", ">=", "<", "<=":
			op := p.next().text
			right, err := p.parseAdd()
			if err != nil {
				return nil, err
			}
			return compareNode{op: op, left: left, right: right}, nil
		}
	}
	return left, nil
}

func (p *parser) parseAdd() (node, error) {
	left, err := p.parseMul()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == tokOp && (p.peek().text == "+" || p.peek().text == "-") {
		op := p.next().text
		right, err := p.parseMul()
		if err != nil {
			return nil, err
		}
		left = arithNode{op: op, left: left, right: right}
	}
	return left, nil
}

func (p *parser) parseMul() (node, error) {
	left, err := p.parseUnaryNoCompare()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == tokOp && (p.peek().text == "*" || p.peek().text == "/" || p.peek().text == "%") {
		op := p.next().text
		right, err := p.parseUnaryNoCompare()
		if err != nil {
			return nil, err
		}
		left = arithNode{op: op, left: left, right: right}
	}
	return left, nil
}

func (p *parser) parseUnaryNoCompare() (node, error) {
	if p.peek().kind == tokOp && p.peek().text == "not" {
		p.next()
		x, err := p.parseUnaryNoCompare()
		if err != nil {
			return nil, err
		}
		return unaryNode{op: "not", x: x}, nil
	}
	if p.peek().kind == tokOp && p.peek().text == "-" {
		p.next()
		x, err := p.parseUnaryNoCompare()
		if err != nil {
			return nil, err
		}
		return negNode{x: x}, nil
	}
	return p.parsePrimary()
}

func (p *parser) parsePrimary() (node, error) {
	t := p.peek()
	switch t.kind {
	case tokLParen:
		p.next()
		x, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		if !p.accept(tokRParen, "") {
			return nil, fmt.Errorf("erl: expected )")
		}
		return x, nil
	case tokString:
		p.next()
		return litNode{value: t.text}, nil
	case tokNumber:
		p.next()
		n, err := strconv.ParseFloat(t.text, 64)
		if err != nil {
			return nil, fmt.Errorf("erl: invalid number %q", t.text)
		}
		return litNode{value: n}, nil
	case tokBool:
		p.next()
		return litNode{value: t.text == "true"}, nil
	case tokNull:
		p.next()
		return litNode{value: nil}, nil
	case tokLBracket:
		p.next()
		items := []node{}
		if !p.accept(tokRBracket, "") {
			for {
				x, err := p.parseOr()
				if err != nil {
					return nil, err
				}
				items = append(items, x)
				if p.accept(tokRBracket, "") {
					break
				}
				if !p.accept(tokComma, "") {
					return nil, fmt.Errorf("erl: expected , or ] in list")
				}
			}
		}
		return listNode{items: items}, nil
	case tokIdent:
		p.next()
		if p.accept(tokLParen, "") {
			args := []node{}
			if !p.accept(tokRParen, "") {
				for {
					x, err := p.parseOr()
					if err != nil {
						return nil, err
					}
					args = append(args, x)
					if p.accept(tokRParen, "") {
						break
					}
					if !p.accept(tokComma, "") {
						return nil, fmt.Errorf("erl: expected , or ) in function call")
					}
				}
			}
			return callNode{name: t.text, args: args}, nil
		}
		parts := []string{t.text}
		for p.accept(tokDot, "") {
			if p.peek().kind != tokIdent {
				return nil, fmt.Errorf("erl: expected path segment")
			}
			parts = append(parts, p.next().text)
		}
		return pathNode{parts: parts}, nil
	default:
		return nil, fmt.Errorf("erl: unexpected token %q", t.text)
	}
}

func eval(n node, ctx map[string]any) (any, error) {
	switch x := n.(type) {
	case litNode:
		return x.value, nil
	case pathNode:
		return resolvePath(x.parts, ctx)
	case listNode:
		out := make([]any, 0, len(x.items))
		for _, item := range x.items {
			v, err := eval(item, ctx)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	case unaryNode:
		v, err := eval(x.x, ctx)
		if err != nil {
			return nil, err
		}
		b, ok := v.(bool)
		if !ok {
			return nil, fmt.Errorf("erl: not requires boolean")
		}
		return !b, nil
	case binaryNode:
		lv, err := eval(x.left, ctx)
		if err != nil {
			return nil, err
		}
		lb, ok := lv.(bool)
		if !ok {
			return nil, fmt.Errorf("erl: %s requires boolean", x.op)
		}
		if x.op == "and" && !lb {
			return false, nil
		}
		if x.op == "or" && lb {
			return true, nil
		}
		rv, err := eval(x.right, ctx)
		if err != nil {
			return nil, err
		}
		rb, ok := rv.(bool)
		if !ok {
			return nil, fmt.Errorf("erl: %s requires boolean", x.op)
		}
		if x.op == "and" {
			return lb && rb, nil
		}
		return lb || rb, nil
	case compareNode:
		lv, err := eval(x.left, ctx)
		if err != nil {
			return nil, err
		}
		rv, err := eval(x.right, ctx)
		if err != nil {
			return nil, err
		}
		return compare(x.op, lv, rv)
	case inNode:
		lv, err := eval(x.left, ctx)
		if err != nil {
			return nil, err
		}
		rv, err := eval(x.list, ctx)
		if err != nil {
			return nil, err
		}
		items, ok := rv.([]any)
		if !ok {
			return nil, fmt.Errorf("erl: in requires a list")
		}
		// A list on the left means set intersection. That makes
		// `actor.roles in ['manager','admin']` behave intuitively.
		if left, ok := lv.([]any); ok {
			for _, candidate := range left {
				for _, item := range items {
					if equal(candidate, item) {
						return true, nil
					}
				}
			}
			return false, nil
		}
		for _, item := range items {
			if equal(lv, item) {
				return true, nil
			}
		}
		return false, nil
	case isNullNode:
		v, err := eval(x.x, ctx)
		if err != nil {
			return nil, err
		}
		return v == nil, nil
	case arithNode:
		lv, err := eval(x.left, ctx)
		if err != nil {
			return nil, err
		}
		rv, err := eval(x.right, ctx)
		if err != nil {
			return nil, err
		}
		return arithmetic(x.op, lv, rv)
	case negNode:
		v, err := eval(x.x, ctx)
		if err != nil {
			return nil, err
		}
		f, ok := number(v)
		if !ok {
			return nil, fmt.Errorf("erl: unary - requires number")
		}
		return -f, nil
	case callNode:
		return callFunction(x.name, x.args, ctx)
	default:
		return nil, fmt.Errorf("erl: unknown node")
	}
}

func arithmetic(op string, a, b any) (any, error) {
	if op == "+" {
		if as, ok := a.(string); ok {
			if bs, ok := b.(string); ok {
				return as + bs, nil
			}
		}
	}
	af, aok := number(a)
	bf, bok := number(b)
	if !aok || !bok {
		return nil, fmt.Errorf("erl: arithmetic %s requires numbers", op)
	}
	switch op {
	case "+":
		return af + bf, nil
	case "-":
		return af - bf, nil
	case "*":
		return af * bf, nil
	case "/":
		if bf == 0 {
			return nil, fmt.Errorf("erl: division by zero")
		}
		return af / bf, nil
	case "%":
		if bf == 0 {
			return nil, fmt.Errorf("erl: modulo by zero")
		}
		return math.Mod(af, bf), nil
	default:
		return nil, fmt.Errorf("erl: unknown arithmetic operator %s", op)
	}
}

var functionArity = map[string]struct{ min, max int }{
	"len":          {1, 1},
	"size":         {1, 1},
	"lower":        {1, 1},
	"upper":        {1, 1},
	"contains":     {2, 2},
	"has":          {2, 2},
	"starts_with":  {2, 2},
	"ends_with":    {2, 2},
	"abs":          {1, 1},
	"round":        {1, 2},
	"min":          {2, 8},
	"max":          {2, 8},
	"coalesce":     {1, 8},
	"now":          {0, 0},
	"today":        {0, 0},
	"days_between": {2, 2},
}

func callFunction(name string, args []node, ctx map[string]any) (any, error) {
	spec, ok := functionArity[name]
	if !ok {
		return nil, fmt.Errorf("erl: unknown function %s", name)
	}
	if len(args) < spec.min || len(args) > spec.max {
		return nil, fmt.Errorf("erl: function %s expects %d..%d arguments", name, spec.min, spec.max)
	}
	vals := make([]any, 0, len(args))
	for _, a := range args {
		v, err := eval(a, ctx)
		if err != nil {
			return nil, err
		}
		vals = append(vals, v)
	}
	switch name {
	case "len", "size":
		switch v := vals[0].(type) {
		case string:
			return float64(len([]rune(v))), nil
		case []any:
			return float64(len(v)), nil
		default:
			return nil, fmt.Errorf("erl: %s requires string or list", name)
		}
	case "lower":
		s, ok := vals[0].(string)
		if !ok {
			return nil, fmt.Errorf("erl: lower requires string")
		}
		return strings.ToLower(s), nil
	case "upper":
		s, ok := vals[0].(string)
		if !ok {
			return nil, fmt.Errorf("erl: upper requires string")
		}
		return strings.ToUpper(s), nil
	case "contains", "has":
		switch v := vals[0].(type) {
		case string:
			s, ok := vals[1].(string)
			if !ok {
				return nil, fmt.Errorf("erl: contains(string) requires string needle")
			}
			return strings.Contains(v, s), nil
		case []any:
			for _, item := range v {
				if equal(item, vals[1]) {
					return true, nil
				}
			}
			return false, nil
		default:
			return nil, fmt.Errorf("erl: contains requires string or list")
		}
	case "starts_with", "ends_with":
		s, ok := vals[0].(string)
		sub, ok2 := vals[1].(string)
		if !ok || !ok2 {
			return nil, fmt.Errorf("erl: %s requires strings", name)
		}
		if name == "starts_with" {
			return strings.HasPrefix(s, sub), nil
		}
		return strings.HasSuffix(s, sub), nil
	case "abs":
		f, ok := number(vals[0])
		if !ok {
			return nil, fmt.Errorf("erl: abs requires number")
		}
		return math.Abs(f), nil
	case "round":
		f, ok := number(vals[0])
		if !ok {
			return nil, fmt.Errorf("erl: round requires number")
		}
		digits := 0
		if len(vals) == 2 {
			d, ok := number(vals[1])
			if !ok {
				return nil, fmt.Errorf("erl: round digits must be number")
			}
			digits = int(d)
			if digits < 0 || digits > 10 {
				return nil, fmt.Errorf("erl: round digits out of range")
			}
		}
		scale := math.Pow10(digits)
		return math.Round(f*scale) / scale, nil
	case "min", "max":
		out, ok := number(vals[0])
		if !ok {
			return nil, fmt.Errorf("erl: %s requires numbers", name)
		}
		for _, v := range vals[1:] {
			f, ok := number(v)
			if !ok {
				return nil, fmt.Errorf("erl: %s requires numbers", name)
			}
			if name == "min" && f < out {
				out = f
			}
			if name == "max" && f > out {
				out = f
			}
		}
		return out, nil
	case "coalesce":
		for _, v := range vals {
			if v != nil {
				return v, nil
			}
		}
		return nil, nil
	case "now":
		return nowString(ctx), nil
	case "today":
		return nowTime(ctx).Format("2006-01-02"), nil
	case "days_between":
		a, err := parseTimeValue(vals[0])
		if err != nil {
			return nil, fmt.Errorf("erl: days_between start: %w", err)
		}
		b, err := parseTimeValue(vals[1])
		if err != nil {
			return nil, fmt.Errorf("erl: days_between end: %w", err)
		}
		return b.Sub(a).Hours() / 24, nil
	default:
		return nil, fmt.Errorf("erl: unknown function %s", name)
	}
}

func nowTime(ctx map[string]any) time.Time {
	if v, ok := ctx["now"]; ok {
		if t, err := parseTimeValue(v); err == nil {
			return t
		}
	}
	return time.Now().UTC()
}

func nowString(ctx map[string]any) string {
	return nowTime(ctx).UTC().Format(time.RFC3339)
}

func parseTimeValue(v any) (time.Time, error) {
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
func resolvePath(parts []string, ctx map[string]any) (any, error) {
	if len(parts) == 0 {
		return nil, fmt.Errorf("erl: empty path")
	}
	var cur any
	var ok bool
	cur, ok = ctx[parts[0]]
	if !ok {
		return nil, fmt.Errorf("erl: unknown root %q", parts[0])
	}
	for _, p := range parts[1:] {
		switch x := cur.(type) {
		case map[string]any:
			cur, ok = x[p]
			if !ok {
				return nil, nil
			}
		case map[string]string:
			cur, ok = x[p]
			if !ok {
				return nil, nil
			}
			cur = any(cur)
		default:
			return nil, nil
		}
	}
	return cur, nil
}

func compare(op string, a, b any) (bool, error) {
	if a == nil || b == nil {
		return false, nil
	}
	switch op {
	case "==":
		return equal(a, b), nil
	case "!=":
		return !equal(a, b), nil
	}
	af, aok := number(a)
	bf, bok := number(b)
	if aok && bok {
		switch op {
		case ">":
			return af > bf, nil
		case ">=":
			return af >= bf, nil
		case "<":
			return af < bf, nil
		case "<=":
			return af <= bf, nil
		}
	}
	as, aok := a.(string)
	bs, bok := b.(string)
	if aok && bok {
		switch op {
		case ">":
			return as > bs, nil
		case ">=":
			return as >= bs, nil
		case "<":
			return as < bs, nil
		case "<=":
			return as <= bs, nil
		}
	}
	return false, fmt.Errorf("erl: cannot compare %T %s %T", a, op, b)
}

func number(v any) (float64, bool) {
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

func equal(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if af, ok := number(a); ok {
		if bf, ok := number(b); ok {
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
			if !equal(x[i], y[i]) {
				return false
			}
		}
		return true
	default:
		return fmt.Sprint(a) == fmt.Sprint(b)
	}
}
