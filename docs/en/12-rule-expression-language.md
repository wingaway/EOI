# 12 · Rule Expression Language (ERL/1.0)

**Chinese original:** [../zh/12-规则表达式语法.md](../zh/12-规则表达式语法.md)

ERL is the deterministic expression language used by business rules, policy conditions, preconditions and operational guards. It is intentionally small: the goal is analyzable, portable, side-effect-free expressions, not a general-purpose programming language.

## 1. Scope and boundaries

ERL evaluates a boolean or scalar over a defined context. It cannot call arbitrary code, mutate state, perform I/O, loop or query the database. Anything requiring iteration or external data must be modeled as a field or capability before evaluation.

## 2. Identity and version

The language is versioned (`ERL/1.0`). Every model package declares the ERL version it requires. A runtime must reject expressions using a newer version than it supports.

## 3. Design principles

- Deterministic: same inputs, same output.
- Total for valid expressions: no hidden exceptions in normal evaluation.
- Statically checkable: unknown paths and type errors are compile-time failures.
- Side-effect free: no writes, no calls, no time zone surprises.
- Explicit null semantics: three-valued logic, no silent coercion.
- Small surface: fewer constructs, easier verification and portability.

## 4. Lexical rules

| Element | Rule |
|---|---|
| Identifier | `[A-Za-z_][A-Za-z0-9_]*`, case-sensitive |
| String | Single quotes; escapes `\'`, `\\`, `\n`, `\r`, `\t`, `\uXXXX`; double quotes unsupported |
| Integer | `0` or non-zero-leading digits; no leading zeros |
| Decimal | `integer.digits`; no scientific notation |
| Boolean | `true` / `false` |
| Null | `null` |
| Keywords | `and`, `or`, `not`, `in`, `is`, `if`, `null`, `true`, `false` |
| Comments | Not supported; documentation belongs to the model, not the rule |

Reserved words cannot be field names or path segments. `if` is a function, not a statement. There is no `%` operator (use `mod(a, b)`) and no string `+` concatenation (use `concat(a, b)`).

## 5. Syntax constructs

| Construct | Syntax | Example |
|---|---|---|
| Logic | `and` / `or` / `not` | `status == 'draft' and lines.count > 0` |
| Comparison | `== != < <= > >=` | `total_amount > 0` |
| Set membership | `in` / `not in` | `status in ['draft', 'confirmed']` |
| Null test | `is null` / `is not null` | `customer is not null` |
| Arithmetic | `+ - * /` | `total_amount + tax_amount` |
| Path | `a.b.c` | `customer.credit_available` |
| Function | `name(args)` | `coalesce(discount, 0)` |
| List | `[...]` | `['sales', 'finance']` |
| Parentheses | `( ... )` | `(a or b) and c` |

There is no ternary operator; use `if(condition, then, else)`.

## 6. Type system

| Type | Literal / construction | Allowed operations |
|---|---|---|
| `boolean` | `true` / `false` | `not`, `and`, `or`, `==`, `!=` |
| `integer` | `0`, `42` | Arithmetic, comparison; promotes to decimal |
| `decimal` | `1.25` | Arithmetic, comparison |
| `string` | `'abc'` | `==`, `!=`, `in`, string functions |
| `date` | `date('2026-11-25')` | Comparison, date functions |
| `datetime` | `datetime('2026-11-25T10:30:00Z')` | Comparison, time functions |
| `currency` | Currency-code literal `'CNY'` | `==`, `!=`, `in`; no arithmetic or ordering |
| `percentage` | `percent(15)` → `0.15` | Comparison; multiplication with numeric |
| `enum<T>` | String literal | `==`, `!=`, `in`; compiler validates membership |
| `reference<T>` | Path | `==`, `!=`, `is null`; no ordering |
| `collection<T>` | Path | `.count`, aggregate functions; no indexing |

Nullable types are written `T?`. Dereferencing a nullable value or nullable relation produces `ERL007_NULL_WARNING`.

### 6.1 Promotion and forbidden zones

- `integer` promotes to `decimal`; the reverse is not allowed.
- `percentage` does not auto-convert to `decimal`. `decimal * percentage → decimal`; `decimal + percentage` is a compile error.
- `currency` is a currency code, not an amount. Amounts use `decimal`. ERL/1.0 has no `Money` type and does no FX conversion; cross-currency comparison must be normalized in the business layer.
- `currency`, `string`, `enum` and `reference` do not support `<` / `>` ordering. Case-insensitive comparison uses `lower(a) == lower(b)`.
- `date` / `datetime` do not support adding an integer; use `date_add_days` / `datetime_add_seconds`.
- `datetime` literals must carry `Z` or an explicit offset and are normalized to UTC before comparison. `date` is a calendar date interpreted in the tenant time zone.

## 7. Paths and context roots

| Root | Meaning | Available in |
|---|---|---|
| `self` | Current business object | Structural, Behavioral |
| `command` | Input of this command | Behavioral |
| `actor` | Actual executor (human / agent / system) | Behavioral, Governance |
| `requester` | Requester | Governance |
| `authorizer` | Authorizer | Governance |
| `owner` | Accountable owner | Governance |
| `grant` | This execution grant | Governance |
| `risk` | Risk context | Governance |
| `relationship` | Pre-resolved boolean relation facts, read-only | Governance / Security |
| `context` | Decision scalar facts such as amount or available credit | Governance / Security |
| `activity` | Current operating activity | Operational |
| `task` | Current task | Operational |
| `objective` | Current objective | Operational |
| `tenant` | Tenant context (currency, time zone) | All |
| `now` | Fixed evaluation time | All |

In Structural/Behavioral, unqualified names resolve to `self.<name>`. In Operational/Governance, roots are mandatory (`task.status`, `grant.amount`); bare fields are not allowed.

Path rules:

- Every path must exist in the model; unknown fields are `ERL003_UNKNOWN_PATH`.
- `relationship.*` is a policy-context root, not a model field; relation names are checked by the policy compiler’s relation schema.
- Relations expand to collections: `lines` is `collection<sales_order_line>`, `lines.quantity` is `collection<decimal>`.
- Every collection has a read-only `.count` pseudo-property.
- Empty collections: `count = 0`, `sum = 0`, `avg = null`, `min/max = null`, `exists = false`.
- No indexing, slicing, lambdas or subqueries. If row-by-row logic is required, add a computed field or capability; do not loop inside a rule.

## 8. Three-valued logic

Comparing with `null` yields `unknown`; `is null` / `is not null` always return `true` or `false`.

| `and` | T | F | U |
|---|---|---|---|
| **T** | T | F | U |
| **F** | F | F | F |
| **U** | U | F | U |

| `or` | T | F | U |
|---|---|---|---|
| **T** | T | T | T |
| **F** | T | F | U |
| **U** | T | U | U |

`not unknown = unknown`. `null == null` is `unknown`, not `true`; use `is null`.

A missing optional field evaluates to `null`. ERL/1.0 has no `present()` / `missing()` reflection. The four-state distinction from the meta-model remains in command validation and audit; if a rule must distinguish “not supplied” from “explicit null”, declare an explicit boolean field such as `discount_provided`.

`if(unknown, a, b)` returns `unknown`. `and`, `or`, `if` and `coalesce` short-circuit; unevaluated branches produce no runtime error.

## 9. Built-in functions

The standard library covers coalesce, null-safe comparison, string length/lower/upper/trim/contains/starts_with/ends_with, numeric abs/round/min/max/mod, date/time construction and arithmetic, and collection count/sum/avg/min/max/exists. Functions are pure and deterministic relative to `now` and `tenant`.

## 10. Evaluation semantics

### 10.1 Failure semantics

A type or path error is a compile error, never a runtime “false”. Division by zero yields a runtime evaluation error; the caller decides whether that is a denial, an escalation or a failed command. Missing optional data yields `null`, not an exception.

## 11. Static checks and error codes

| Code | Meaning |
|---|---|
| `ERL001_SYNTAX` | Syntax error |
| `ERL002_TYPE_MISMATCH` | Type mismatch |
| `ERL003_UNKNOWN_PATH` | Unknown path or field |
| `ERL004_UNKNOWN_FUNCTION` | Unknown function or arity |
| `ERL005_INVALID_LITERAL` | Invalid literal or enum value |
| `ERL006_NULLABILITY` | Unsafe dereference of a nullable value |
| `ERL007_NULL_WARNING` | Nullable dereference warning |
| `ERL008_DIVISION_BY_ZERO` | Statically detectable division by zero |
| `ERL009_VERSION` | Unsupported language version |

## 12. Conflict detection

The compiler checks rule sets for direct contradictions, unreachable branches, shadowed conditions and policies that can never be satisfied. It does not attempt to prove arbitrary theorem-like properties; it rejects what it can prove unsafe.

## 13. Integration with the three model layers

- Structural uses ERL for constraints and computed validation.
- Behavioral uses ERL for preconditions, postconditions and transition guards.
- Operational uses ERL for task guards, deadlines and completion criteria.
- Governance uses ERL for policy conditions, risk thresholds and delegation limits.

## 14. Versioning and compatibility

Additive functions and operators require a minor version. Semantic changes require a major version. A package declares its required ERL version; the compiler and runtime must agree.

## 15. Conformance tests

Every implementation must pass a shared conformance suite covering lexical edge cases, type promotion, null logic, path resolution, short-circuiting, error codes and numeric precision. An expression that evaluates differently in two runtimes is a defect.

## 16. Explicitly out of scope for v1

Loops, user-defined functions, imports, network access, database queries, mutation, regex-heavy constructs, currency conversion, timezone arithmetic beyond explicit functions and arbitrary JSON traversal.

## 17. Next steps

Expand the conformance suite, add a policy-specific relation schema, and publish a stable ERL grammar and test corpus alongside the compiler.
