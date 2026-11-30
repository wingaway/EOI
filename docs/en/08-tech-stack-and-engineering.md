# 08 · Technology Stack and Engineering Structure

**Chinese original:** [../zh/08-技术栈与工程结构.md](../zh/08-技术栈与工程结构.md)

EOI chooses languages by execution risk, not by fashion. The core is a modular monolith: strong boundaries between modules, one deployable unit by default, explicit extraction points when scale demands it.

## 1. Language boundaries

### 1.1 Go — business and platform core

Go owns the API gateway, model compiler, business/behavior runtime, operational runtime, governance enforcement, persistence, billing, authentication, audit and CLI. Its strengths are deterministic concurrency, predictable latency, simple deployment and a strong standard library.

### 1.2 Python — intelligence and analysis

Python owns enterprise understanding, document extraction, model drafting, analytics, evaluation and ML experiments. It does not own transaction commits, authorization decisions or production writes. Python calls the core through explicit APIs.

### 1.3 Rust — edge and high-assurance components

Rust is reserved for the local device agent, signing/verification, high-throughput edge execution and components where memory safety and predictable performance matter. It is not used to rewrite the business core for novelty.

### 1.4 TypeScript — experience layer

TypeScript owns the operator console, workspace UI, Model Studio and mobile/web experiences. The UI is a projection of model metadata and server-side authorization; it never becomes a second policy engine.

## 2. Stack overview

| Concern | Choice |
|---|---|
| Core language | Go |
| Intelligence | Python |
| Edge/device | Rust where required |
| UI | TypeScript / modern web |
| Database | PostgreSQL 17 with RLS |
| Events | Transactional outbox + worker |
| Auth | Static (local), JWT/OIDC/JWKS, mTLS |
| Secrets | Local AES-256-GCM key file, Vault Transit, AWS KMS |
| Observability | Prometheus, structured traces, audit chain |
| Deployment | Native systemd + nginx; no Docker required |

## 3. Modular monolith

A modular monolith is not a pile of packages. Each module owns its data, exposes a narrow interface and communicates through explicit contracts. Modules may be extracted into services when a measured boundary requires it, but distribution is a deployment decision, not an architecture starting point.

## 4. Repository layout

```text
cmd/                 CLI entry points
internal/            domain modules and adapters
api/                 OpenAPI and HTTP contracts
deploy/              systemd, nginx, PostgreSQL, OIDC, observability
domainpacks/         industry model packages
spec/                model and protocol specifications
scripts/             verification and operations scripts
docs/                English and Chinese documentation
```

Internal modules are organized by domain, not by technical layer alone: `kernel`, `model`, `pg`, `api`, `eep`, `operating`, `capability`, `governance`, `intelligence`, `ui`, `billing`, `authn`, `device`, `observability`.

## 5. Data architecture

- PostgreSQL is the system of record.
- Every tenant table has RLS.
- Model definitions and runtime instances are separate.
- Events are append-only; state is a projection.
- Outbox guarantees at-least-once publication; consumers are idempotent.
- Migrations are versioned, replayable and tested against a clean database.

## 6. Compiler and runtime share semantics

There is one schema and one rule evaluator. The compiler uses them to reject invalid models; the runtime uses them to execute valid ones. Divergence between the two is treated as a defect, not a feature.

## 7. Three configuration tiers

| Tier | Purpose | Safety |
|---|---|---|
| Local | Demo and development | Explicit insecure defaults allowed |
| Pilot | Real data, limited users | Signed models, real auth, backups |
| Production | Commercial operation | Preflight gate, no default secrets, audit archive |

Configuration is environment-driven; production refuses unsafe defaults at startup.

## 8. Key assumptions

1. PostgreSQL is available and operated competently.
2. The enterprise can supply real operating facts and an accountable owner.
3. Models are versioned and changes are reviewed.
4. External systems remain systems of record for their domains.
5. AI output is treated as a proposal until validated.

## 9. What not to do

- Do not put industry `if/else` branches in the core.
- Do not let the UI enforce authorization.
- Do not let an LLM write the transaction database.
- Do not make every module a microservice on day one.
- Do not publish a model without compilation and approval.
- Do not treat a successful API call as a valid business outcome.

## 10. First implementation order

1. Kernel types and model envelope.
2. PostgreSQL schema, RLS and migrations.
3. Compiler and immutable release storage.
4. Behavior runtime and command execution.
5. EEP Grant and session lifecycle.
6. Operational runtime and capability bindings.
7. Operator console and role-based workspaces.
8. Commercial control plane and production preflight.
