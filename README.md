# EOI · Enterprise Operating Intelligence

[![CI](https://github.com/wingaway/EOI/actions/workflows/ci.yml/badge.svg)](https://github.com/wingaway/EOI/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.24%2B-00ADD8.svg)](https://go.dev/)
[![PostgreSQL](https://img.shields.io/badge/PostgreSQL-17-336791.svg)](https://www.postgresql.org/)

**Describe any enterprise with one meta-model. Understand a specific enterprise with AI. Validate the model with a compiler. Run the business on one governed runtime.**

EOI is an industry-agnostic enterprise operating kernel. The core contains no industry-specific business branches; industry semantics live in domain packs. It combines:

- an **enterprise meta-model** and operating model (EOM);
- a **deterministic compiler** that validates, versions and packages models;
- a **general runtime** for commands, goals, capabilities, agents, devices and workspaces;
- an **execution protocol (EEP)** that separates authorization, execution and accountability;
- a **security and governance control plane** with policy, risk, grants, delegation and audit;
- a **commercial control plane** with tenants, plans, quotas, invoices and platform operations;
- a **human interaction layer** (EOI-IL) that separates intent, proposal, decision, authorization, execution and verification;
- a **model-driven web workbench** at `/workspace/`, a bilingual operator console at `/ui/`, and a standalone visual prototype.

> This repository is the open-source core (`EOI Core`). It is a production-capable foundation, not a complete SaaS. See [Scope and status](#scope-and-status).

## Why EOI

Traditional ERP encodes one opinion of how an industry should run. Every enterprise then pays for customization, and every customization forks the product. EOI takes a different path:

```
enterprise facts → understanding → model → compile → publish → execute → observe → evolve
```

The core stays small and stable. Industry and enterprise differences are expressed as versioned models, capability providers and connectors. A model change is validated by the same semantics that execute it, released as an immutable package, canaried and rolled back.

AI is powerful but never the transaction executor. It may understand, plan, propose and request execution. Production change requires compilation and human approval; transactions require a Grant and a deterministic handler.

## Architecture at a glance

| Layer | Responsibility |
|---|---|
| **Enterprise Model** | Meta-model, structural / behavioral / operational models, EOM, compiler and release |
| **Enterprise Intelligence** | Understanding, model drafting, analysis, agents, LLM gateway |
| **Enterprise Orchestration** | Objectives, activities, tasks, capability discovery, dynamic orchestration |
| **Enterprise Execution** | EEP, business / AI / device runtimes, connectors and adapters |
| **Enterprise Infrastructure** | PostgreSQL, events, storage, deployment, keys, audit archive |

Security, governance, audit and data consistency cross all layers. They are not a sixth layer.

### Three cores

1. **Enterprise Model** — makes the enterprise describable.
2. **Enterprise Runtime** — makes the model executable.
3. **Enterprise Intelligence** — makes the model improvable.

All three share one type system, one rule language (ERL/1.0) and one set of lifecycle and permission semantics.

## Interaction layer and web workbench

EOI does not treat the interface as an ERP dashboard, a chat window, or a set of industry pages. The interaction layer is a separate architecture between the enterprise model and the person: it understands intent, resolves enterprise targets and context, renders a validated presentation contract, and routes every action through authorization and execution boundaries.

The maintained specification is bilingual and normative:

- [16 · Interaction philosophy](docs/en/16-interaction-philosophy.md) · [16 · 交互哲学](docs/zh/16-交互哲学.md)
- [17 · Interaction architecture](docs/en/17-interaction-architecture.md) · [17 · 交互架构](docs/zh/17-交互架构.md)
- [18 · Interaction boundaries](docs/en/18-interaction-boundaries.md) · [18 · 交互边界](docs/zh/18-交互边界.md)
- [19 · Full development stance](docs/en/19-full-development-stance.md) · [19 · 全量开发立场](docs/zh/19-全量开发立场.md)
- [20 · Web workbench contract](docs/en/20-web-workbench.md) · [20 · Web 工作台契约](docs/zh/20-Web工作台.md)

The maintained web client lives at [`web/`](web/), is embedded into the Go binary with `//go:embed`, and is served at `/workspace/`. It is a model-driven workbench, not a static concept page: it loads the active compiled package, workspace schemas, operating records, EEP sessions, capability maps, audit entries and model diffs from the `/v1` API. It renders one shared case spine across six lenses, derives claims and evidence from source records, and keeps decision, authorization, execution and verification as separate states. The browser composes requests; it does not execute business transactions by itself.

[`prototype/web/`](prototype/web/) remains a dependency-free visual argument and design reference. It uses illustrative data only and is not the production path. It never executes a business transaction.

The project is developed in full, not as an MVP or a vertical slice. The build order in the architecture documents is a dependency order, not a reduced product scope. The binding rules and the definition of done are in [19 · Full Development Stance](docs/en/19-full-development-stance.md).

## Formal core

EOI treats an enterprise as an executable formal system, not a catalogue of vertical features. The current core makes that claim falsifiable:

- **Three axioms**: representation completeness, execution determinism, change accountability.
- **Five closures**: ontology, semantics, governance, evolution and self-reference.
- **Two independent rule evaluators**: `internal/erl` is the production evaluator; `internal/erlref` is a separately written reference with canonical AST digests and differential tests.
- **Event contracts are enforced in every execution path**: PostgreSQL, the in-memory runtime and the reference interpreter all reject missing required fields or evidence with the same refusal class.
- **A reference interpreter** independent of PostgreSQL and HTTP, plus differential step/trace tests against the production runtime.
- **A model-space generator** with chain/ring/star/mesh topologies, simple/guarded lifecycle profiles, valid semantic mutations and a compile-preserving minimizer.
- **`eoi-core verify` as an executable proof tool**: invariant catalog I1–I8, per-package proof scripts, reference/runtime differential, `-strict`, `-waive`, and JSON witnesses. Every shipped package has a conventional script, so `verify -all -strict` is the release gate rather than an optional demo.
- **Proof-bound model evolution**: `eoi-core evolve` applies a JSON-Pointer change set, proves the resulting package, checks evolution compatibility, and binds the proof digest to the compiled digest. A change that compiles but fails its proof is rejected before it can become a release.
- **A universal projection with a governed execution loop**: role-scoped surfaces carry `CommandBinding` descriptors; `eoi-core project -execute` resolves the binding, checks a bounded Grant and runs the deterministic runtime. `projection.GrantFromEEP` narrows, never widens, a production EEP grant; EEP remains the authority of record.
- **A self-model** (`spec/self-model.json` + `spec/self-model.script.json` + `spec/self-model.change.json`) that EOI compiles, proves and evolves with its own tools, including approval-gated apply and rollback.
- **A falsifiable model space**: 24 generated variants pass strict proof; semantic mutants (weakened rule, dropped precondition, dropped event contract, dropped evidence) are rejected by the same proof scripts.

Read the formal contract in [spec/axioms.md](spec/axioms.md), [spec/semantics.md](spec/semantics.md), [spec/evolution.md](spec/evolution.md) and [spec/self-model.md](spec/self-model.md).

```bash
go run ./cmd/eoi-core verify -all -strict
go run ./cmd/eoi-core verify -pack spec/self-model.json -script spec/self-model.script.json -strict -witness artifacts/self-proof.json
go run ./cmd/eoi-core evolve -pack spec/self-model.json -changeset spec/self-model.change.json -script spec/self-model.script.json -strict -out artifacts/self-model.change.proof.json
go run ./cmd/eoi-core generate -entities 5 -topology mesh -state-profile guarded -out artifacts/generated-model.json
go run ./cmd/eoi-core generate -entities 2 -space artifacts/model-space
go run ./cmd/eoi-core project -pack spec/self-model.json -role architect -out artifacts/self-projection.html
go run ./cmd/eoi-core project -pack domainpacks/sales_order.json -workspace sales_workspace \
  -id o1 -execute ConfirmOrder -attrs '{"customer_id":"c1","amount":10}' -grant sales_order.confirm
```

The projection is a model-generated surface, not a hand-written industry console. It does not fabricate data; execution requires a Grant, an approval id when the binding is high-risk, and the deterministic runtime. The HTML carries the same binding as the CLI executor, but the browser does not execute transitions by itself.

## What is implemented

- **PostgreSQL 17 persistence** with row-level security across tenant data, model packages, entities, events, grants, audit chain, providers and roles.
- **Model compiler** with parsing, type checking, semantic validation, dependency analysis, policy checks, compatibility analysis, tests and immutable packaging.
- **Executable EOM**: nine enterprise-model checks, per-element provenance/approval and a release gate that blocks unapproved inferred elements.
- **Typed model evolution**: JSON-Pointer change sets, proof-bound compilation, package diff/impact and a migration plan with review/replay flags; PostgreSQL rejects a change set without a strict proof bound to the derived digest.
- **Capability strategy**: L1–L4 map, L1–L5 maturity, eight portfolio dimensions, typed gaps, build/buy/partner/retain/retire dispositions and serial/parallel/conditional composition.
- **Dynamic orchestration**: priority scheduling, capacity, preemption, condition evaluation, bounded retries, dependent blocking and replan/escalation.
- **AI enterprise design**: multi-entity drafts and a privacy gateway with redaction, budgets and audit events.
- **Multi-org and streaming data**: policy/role inheritance, group consolidation, internal-transaction elimination, device attestation/trusted time and CDC checkpoints with purpose limitation.
- **Model-driven experience**: role schemas and field/action projections generated from the compiled package.
- **Release lifecycle**: publish, canary, activate, rollback, diff and impact analysis.
- **Behavior runtime**: commands, preconditions, state transitions, rules, events and effects.
- **EEP**: providers, manifests, execution requests, signed grants, sessions, results, evidence and accountability records.
- **Operating runtime**: goals, activities, tasks, outcomes, capability bindings and replanning.
- **Capability network**: definitions, providers, bindings, quality/cost evidence, SLO and fallback.
- **Governance**: policy decision and enforcement, risk tiers, approval, delegation chains, audit WORM and export.
- **Enterprise intelligence**: understanding, model drafts, operating analysis, OpenAI-compatible LLM gateway and tool allow-list gateway.
- **Devices**: registry, local-agent protocol, offline grants, signed commands and evidence.
- **Commercial baseline**: plans, quotas, usage, Stripe Checkout invoices, webhooks and platform operations.
- **Model-driven web workbench** at `/workspace/` with one shared case spine, six lenses, derived claims and evidence, SVG relationship and capability visualizations, governed decision / authorization / execution flows, model atlas and governance ledger.
- **Operator console** at `/ui/` with English default and Chinese switching; eight role-oriented workspaces.
- **Native deployment**: systemd + nginx + PostgreSQL, HA streaming replica, WAL archiving and PITR scripts. Docker is not required.
- **Bilingual documentation**: English design series and a maintained Chinese design series; the interaction and development series (`16`–`20`) is kept semantically aligned in both languages.

The test suite covers unit, integration, PostgreSQL, OIDC, payment, provider, KMS, rate limiting, UI E2E, backup/restore and HA drills. Run `go test ./...` for the current result.

## Quick start

### Prerequisites

- Go 1.24+
- PostgreSQL 17 (local or remote)
- PowerShell 7+ on Windows, or bash on Linux/macOS
- Optional: Chromium for UI E2E; Dex for real OIDC; Prometheus/Grafana for observability

### Offline demo (no database)

```bash
go test ./...
go run ./cmd/eoi-core validate
go run ./cmd/eoi-core demo
```

`demo` writes a static console to `artifacts/eoi-core-ui.html`.

### Run against PostgreSQL

```bash
export EOI_PG_DSN='postgres://eoi_app:eoi_app@127.0.0.1:55432/eoi_core?sslmode=disable'
go run ./cmd/eoi-core provision -tenant demo -pack domainpacks/sales_order.json -name "Demo" -plan free
go run ./cmd/eoi-core serve -addr 127.0.0.1:8099 -tenants demo \
  -auth static -token local-dev-token-0123456789abcdef -actor local-operator -roles sales
```

Open `http://127.0.0.1:8099/workspace/` for the model-driven workbench, or `http://127.0.0.1:8099/ui/` for the Operator Console. Tenant `demo`, token `local-dev-token-0123456789abcdef`.

### One-command demo reset

```bash
EOI_MODEL_SIGNING_KEY=local-model-signing-key-v1 \
go run ./cmd/eoi-core demo-reset \
  -dsn "$EOI_PG_DSN" \
  -base domainpacks/sales_order.json
```

The reset recreates the demo tenant with English demo data, a signed model release, eight workspaces and sample entities.

### Production-like local stack

See [deploy/README.md](deploy/README.md) for PostgreSQL roles, migrations, systemd, nginx, OIDC, KMS, backups and HA. The production preflight gate rejects default tokens, local KMS, unsigned models and missing audit archive when `EOI_ENV=production`.

## Repository layout

```text
cmd/                 CLI entry point
internal/            domain modules and adapters
web/                 model-driven web workbench, embedded at /workspace/
prototype/web/       dependency-free visual and interaction prototype
api/                 HTTP/OpenAPI contracts
deploy/              systemd, nginx, PostgreSQL, OIDC, observability
domainpacks/         industry model packages
scripts/             verification, E2E and operations scripts
spec/                formal axioms, semantics, self-model and protocol specifications
docs/en/             English design series
docs/zh/             Chinese design series and maintained bilingual counterparts
```

Key modules:

| Module | Purpose |
|---|---|
| `internal/kernel` | Model types, envelope, validation, event-contract enforcement |
| `internal/erl` | Production rule expression parser/evaluator |
| `internal/erlref` | Independent reference evaluator and canonical AST digest |
| `internal/model` | Compiler, release and compatibility |
| `internal/semantics` | Reference interpreter and differential contract |
| `internal/generator` | Model-space generator, semantic mutations and minimizer |
| `internal/verify` | Invariant catalog, proof scripts, witnesses and differential checks |
| `internal/projection` | Universal surface renderer, command bindings and governed executor |
| `internal/pg` | PostgreSQL persistence, RLS, migrations |
| `internal/api` | HTTP API and handler wiring |
| `internal/eep` | Execution protocol and grants |
| `internal/operating` | Goals, tasks and outcomes |
| `internal/capability` | Capability network and bindings |
| `internal/governance` | Policy, risk, approval and audit |
| `internal/intelligence` | Understanding, drafts, LLM and tool gateway |
| `internal/device` | Device registry and local-agent protocol |
| `internal/ui` | Operator console and i18n |
| `web` | Embedded model-driven workbench: case spine, six lenses, SVG visualizations, EEP and governance surfaces |
| `internal/billing` | Plans, quotas and invoices |

## Documentation

### English

- [Documentation map](docs/README.md)
- [00 · Management paradigm](docs/en/00-management-paradigm.md)
- [01 · Architecture overview](docs/en/01-architecture-overview.md)
- [02 · Enterprise meta-model](docs/en/02-enterprise-meta-model.md)
- [03 · Model compilation and runtime](docs/en/03-model-compilation-and-runtime.md)
- [04 · Execution protocol (EEP)](docs/en/04-execution-protocol-eep.md)
- [05 · Capability architecture](docs/en/05-capability-architecture.md)
- [06 · Enterprise operating model](docs/en/06-enterprise-operating-model.md)
- [07 · Runtime and device platform](docs/en/07-runtime-and-device-platform.md)
- [08 · Technology stack and engineering](docs/en/08-tech-stack-and-engineering.md)
- [09 · Roadmap and open questions](docs/en/09-roadmap-and-open-questions.md)
- [10 · Product architecture blueprint](docs/en/10-product-architecture-blueprint.md)
- [12 · Rule expression language](docs/en/12-rule-expression-language.md)
- [13 · Unified security architecture](docs/en/13-unified-security-architecture.md)
- [14 · Security and governance specification](docs/en/14-security-and-governance-spec.md)
- [15 · Semantic closure](docs/en/15-semantic-closure.md)
- [16 · Interaction philosophy](docs/en/16-interaction-philosophy.md)
- [17 · Interaction architecture](docs/en/17-interaction-architecture.md)
- [18 · Interaction boundaries](docs/en/18-interaction-boundaries.md)
- [19 · Full development stance](docs/en/19-full-development-stance.md)
- [20 · Web workbench contract](docs/en/20-web-workbench.md)

### Chinese design series

The Chinese design series (`00`–`14` and the maintained bilingual `16`–`20`) is in [`docs/zh/`](docs/zh/). It is a design record, not a frozen archive. The status and acceptance reports `30`–`49` remain in git history but are not part of the current tree. The English series is the maintained international entry point for `00`–`15`; the interaction and development series `16`–`20` is maintained in both languages.

## UI language

The workbench and console default to English. The top bar switches between **EN** and **中文**. The choice is stored in `localStorage` under `eoi.workbench.lang` for `/workspace/` and `eoi.lang` for `/ui/`; any value other than `zh` falls back to English.

## Security

- Do not deploy with default tokens or the local KMS.
- Set `EOI_ENV=production` and run `eoi-core preflight` before starting.
- Use TLS, real OIDC, signed models, encrypted provider credentials and an audit archive.
- Report vulnerabilities privately; see [SECURITY.md](SECURITY.md).

## Contributing

Issues and pull requests are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md) and [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) first. For a quick check:

```bash
go test ./...
go vet ./...
```

## License

Apache License 2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).

## Scope and status

EOI Core is a production-capable foundation, not a complete commercial SaaS. The following remain outside the current scope:

- tax calculation, refunds and collections automation;
- self-service tenant signup and self-service billing portal;
- direct PKCS#11/HSM adapters;
- automatic failover and leader election;
- cross-region active-active;
- a full marketplace for domain packs and capability providers.

See [09 · Roadmap](docs/en/09-roadmap-and-open-questions.md) for the current state and open questions.
