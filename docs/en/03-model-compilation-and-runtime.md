# 03 · Model Compilation and Runtime

**Chinese original:** [../zh/03-模型编译与运行.md](../zh/03-模型编译与运行.md)

A model is not executable because it is valid JSON. It becomes executable only after compilation, packaging, publication and activation. The same semantic definitions must drive both compile-time validation and runtime execution; otherwise the system validates one thing and runs another.

## 1. Position of the five stages

```
author → compile → package → publish → execute
            ↑                      │
            └──── observe/evolve ──┘
```

- **Authoring** produces structural, behavioral and operational definitions.
- **Compilation** validates, analyzes and packages.
- **Publication** makes an immutable package available and activates it under control.
- **Execution** interprets the active package.
- **Observation** produces facts for the next model change.

## 2. Model envelope

Every package is wrapped in a common envelope:

| Field | Purpose |
|---|---|
| `model_id` | Stable identity |
| `version` | Semantic version of the package |
| `kind` | Domain pack, enterprise model, extension |
| `schema_version` | Meta-model schema version |
| `requires` | Dependency constraints on other packages |
| `definitions` | Structural / behavioral / operational definitions |
| `policies` | Governance and permission declarations |
| `tests` | Compile-time test declarations |
| `provenance` | Author, source, timestamp, evidence |
| `signature` | Optional signature over the canonical package |

The envelope makes dependencies, provenance and compatibility explicit.

## 3. Eight compiler stages

| # | Stage | Checks | Typical failure |
|---|---|---|---|
| 1 | Parsing | Syntax, schema shape | Malformed JSON, missing structure |
| 2 | Type checking | Properties, objects, relation types | Type mismatch, dangling reference |
| 3 | Semantic validation | Business semantics | Unreachable state, contradictory rule, activity without output |
| 4 | Dependency analysis | Dependency graph | Missing or deprecated dependency |
| 5 | Policy validation | Governance | Excessive permission, accountability vacuum, unsafe delegation chain |
| 6 | Compatibility analysis | Change impact | Breaking existing business or historical data |
| 7 | Test generation and execution | Behavioral and boundary tests | Missing edge case, concurrency issue |
| 8 | Runtime packaging | Immutable package | Incomplete dependency, version mismatch |

The compiler is not a linter. It is the gate that prevents an unsafe enterprise model from reaching production.

## 4. Versions and release

### 4.1 Four version concepts

| Version | Applies to |
|---|---|
| **Meta-model schema version** | The language used to express models |
| **Definition version** | Individual type, behavior or policy |
| **Package version** | The compiled, immutable model package |
| **Instance model version** | The package version under which a business instance was created |

### 4.2 Three upgrade strategies

- **Compatible** — additive change; existing instances continue to run.
- **Migrating** — requires a data or behavior migration; the compiler must prove a path.
- **Breaking** — incompatible; requires a new major version and an explicit cut-over plan.

### 4.3 Release lifecycle

`draft → compiled → approved → canary → active → deprecated → retired`

Publication requires human approval. Canary routes a bounded share of traffic to the new package and compares outcomes, errors and latency. Rollback activates the previous immutable package; it does not mutate the failed one.

## 5. Runtime components

| Component | Responsibility |
|---|---|
| **Object Runtime** | Load definitions, validate instances, enforce lifecycle and constraints |
| **Behavior Runtime** | Execute command handlers with preconditions, authorization, transition, events and effects |
| **Operational Runtime** | Run goals, activities, tasks, orchestration plans and replanning |
| **Capability Runtime** | Resolve capability definitions, providers and bindings; route execution |
| **Event Runtime** | Persist, publish and replay business events |
| **Governance Runtime** | Evaluate policy, risk, approval and delegation at execution time |
| **UI Runtime** | Project model metadata into workspaces, forms, lists and actions |

### 5.1 Behavior runtime command chain

```
request → authenticate → authorize → load aggregate → check preconditions
        → execute handler → validate postconditions → append events
        → update projection → return result/evidence
```

Every step is auditable. Side effects are committed with the business transaction or recorded in an outbox; they are not fired blindly after commit.

### 5.2 Operational runtime

The operational runtime consumes goals and produces activities, tasks and plans. Plans are versioned. Replanning is explicit and preserves the link between the new plan and the facts that caused it.

### 5.3 UI runtime

UI is a projection, not a second source of truth. Fields, sections, actions and permissions come from the model and role schema; the UI never decides what is allowed.

## 6. Event runtime

### 6.1 Event structure

Events carry event ID, type, aggregate ID, aggregate version, tenant, actor, timestamp, correlation ID, causation ID, payload and schema version.

### 6.2 Reliable publication

Events are written to an outbox in the same transaction as the state change, then published by a worker with idempotency and retry. Consumers must be idempotent.

### 6.3 Event classes

Domain events (business facts), integration events (cross-system), audit events (who did what) and metric events (observation). They have different retention and access rules.

## 7. Governance runtime

### 7.1 Unified authorization context

Every execution request carries: tenant, actor, role, objective, capability, target entity, command, risk tier, delegation chain, policy version and request ID. The policy decision point returns allow/deny/escalate with obligations. The enforcement point applies the decision and records evidence.

## 8. Storage partitioning

Model definitions, model packages, runtime instances, events, audit records, grants and projections are stored separately. Tenant data is isolated by row-level security. Historical versions are retained; active state points to an immutable release.

## 9. Compiler and runtime must share semantics

A compiler that validates a different language from the runtime is worse than no compiler: it creates false confidence. EOI uses one schema, one type system, one rule evaluator and one lifecycle definition for both.

## 10. Compiler delivery baseline

The current implementation covers: envelope parsing, structural and behavioral type checks, dependency resolution, policy checks, compatibility classification, package digest and signature verification, and immutable release storage. It intentionally does not attempt arbitrary automatic data migration.

## 11. Model Evolution Engine

The evolution engine observes outcomes, errors, bottlenecks and drift; proposes changes; runs them through the same compiler; and records the evidence behind each accepted or rejected proposal. AI may generate the proposal, but it cannot bypass compilation, approval or canary.

## 12. Non-negotiable rules

1. No model reaches production without compilation and approval.
2. A published package never changes in place.
3. Runtime behavior is derived from the active package, not from hard-coded industry branches.
4. Every execution records the package version used.
5. Rollback is a first-class operation, tested before it is needed.
