# 12 · Rule Expression Language (ERL/1.0)

**Chinese original:** [../zh/12-规则表达式语法.md](../zh/12-规则表达式语法.md)

ERL is the deterministic expression language used by model rules, constraints and command preconditions. It is intentionally small: no arbitrary code, mutation, I/O, loops or database access. This document describes the subset **implemented by `internal/erl`**; it is a contract, not an aspiration.

The reference implementation in `internal/erlref` is written independently and checked against production by differential tests. If the two disagree, the build fails.

## 1. Values

| Value | Go representation | Literal |
|---|---|---|
| boolean | `bool` | `true`, `false` |
| number | `float64` and integer types | `0`, `42`, `1.25` |
| string | `string` | `'draft'` or `"draft"` |
| null | `nil` | `null` |
| list | `[]any` | `['a', 'b']` |

There is no static type checker beyond syntax and function arity. Type errors are runtime errors and rule callers treat them as denial. Numbers compare with an absolute tolerance of `1e-9`.

## 2. Lexical rules

| Element | Rule |
|---|---|
| Identifier | `[A-Za-z_][A-Za-z0-9_]*`, case-sensitive |
| String | Single or double quotes; escapes `\n`, `\r`, `\t`, `\\`, `\'`, `\"` |
| Number | Digits with optional decimal point; no sign in the literal (use unary `-`) |
| Boolean | `true` / `false` |
| Null | `null` |
| Keywords | `and`, `or`, `not`, `in`, `is` |
| Comments | Not supported |

There is no `if`, no `not in`, no `is not null`, no `date()` / `datetime()` constructor and no regex. Use `not (x in [...])` and `is null`.

## 3. Operators

| Construct | Syntax | Example |
|---|---|---|
| Logic | `and` / `or` / `not` | `status == 'draft' and amount > 0` |
| Comparison | `== != < <= > >=` | `total > 0` |
| Set membership | `in` | `status in ['draft', 'confirmed']` |
| Null test | `is null` | `customer is null` |
| Arithmetic | `+ - * / %` | `amount % 2 == 0` |
| String concatenation | `+` when both operands are strings | `first + ' ' + last` |
| Unary minus | `-x` | `-amount < 0` |
| Path | `a.b.c` | `self.customer_id` |
| Function | `name(args)` | `coalesce(note, '')` |
| List | `[...]` | `['sales', 'finance']` |
| Parentheses | `( ... )` | `(a or b) and c` |

Precedence, high to low: primary/call/path, unary `not`/`-`, `* / %`, `+ -`, comparison/`in`/`is null`, `and`, `or`. Comparison is non-associative; write parentheses for chained intent.

## 4. Paths and context

A path starts at a context root. A missing root is an evaluation error; a missing nested field resolves to `null`. A path through a non-map value also resolves to `null`.

The deterministic runtime provides:

| Root | Meaning |
|---|---|
| `self` | Current entity attributes plus `state` |
| `command` | Command name, `from`, `to`, `risk` |
| `actor` | `id`, `kind` |
| `tenant` | `id` |
| `now` | RFC3339 evaluation time |
| `risk` | Command risk |

`supplied` values may add roots or override `self`/`command` in the in-memory runtime. Production EEP contexts add grant and policy facts before evaluation; a rule must not assume a root that its execution path does not provide.

## 5. Null and boolean semantics

This is **two-valued**, not SQL three-valued:

- Any comparison with `null` returns `false`, including `null == null`.
- `!=` with one `null` returns `true` because it is the negation of `==`.
- `is null` returns `true` exactly when the value is `nil`.
- `and` and `or` require boolean operands and short-circuit.
- `not` requires a boolean.
- A bare non-boolean expression is an error when used as a rule predicate.

A missing optional field therefore behaves as `null`; use `is null` when absence matters.

## 6. Built-in functions

| Function | Arity | Behaviour |
|---|---|---|
| `len(x)`, `size(x)` | 1 | rune length of a string or length of a list |
| `lower(s)`, `upper(s)` | 1 | case conversion |
| `contains(x, y)`, `has(x, y)` | 2 | substring or list membership |
| `starts_with(s, p)`, `ends_with(s, p)` | 2 | prefix/suffix |
| `abs(n)` | 1 | absolute value |
| `round(n, digits?)` | 1–2 | decimal rounding, `0..10` digits |
| `min(...)`, `max(...)` | 2–8 | numeric extrema |
| `coalesce(...)` | 1–8 | first non-null value |
| `now()` | 0 | RFC3339 UTC time from `ctx["now"]` or wall clock |
| `today()` | 0 | UTC calendar date |
| `days_between(a, b)` | 2 | `b - a` in days; RFC3339 or `YYYY-MM-DD` |

`now()` and `today()` are the only functions that read a clock. Tests and proofs must supply `now` in the context. `internal/erlref` provides a canonical AST digest so model evolution can detect semantic drift caused only by formatting or regrouping.

## 7. Evaluation failures

| Failure | Result |
|---|---|
| Syntax error | parse error |
| Unknown function or wrong arity | parse/validation error |
| Unknown root | evaluation error |
| Type mismatch | evaluation error |
| Division or modulo by zero | evaluation error |
| Non-boolean rule result | evaluation error |

Rule callers treat every evaluation error as a rejection. The error is part of the refusal witness, not a silent `false`.

## 8. Versioning and conformance

Additive syntax or functions require a minor version; semantic changes require a major version. A package declares the ERL version it requires.

Conformance is executable:

```bash
go test ./internal/erl ./internal/erlref ./internal/verify -count=1
go run ./cmd/eoi-core verify -pack spec/self-model.json -script spec/self-model.script.json -strict
```

The conformance suite covers lexical edge cases, precedence, short-circuiting, null behaviour, path resolution, functions and error parity. Any expression that evaluates differently in `internal/erl` and `internal/erlref` is a defect.

## 9. Out of scope for v1

Loops, user-defined functions, imports, network access, database queries, mutation, lambdas, indexing/slicing, regex, currency conversion, timezone arithmetic beyond explicit functions and arbitrary JSON traversal.
