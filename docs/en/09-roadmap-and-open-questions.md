# 09 · Roadmap and Open Questions

**Chinese counterpart:** [../zh/09-演进路线与开放问题.md](../zh/09-演进路线与开放问题.md)

EOI is a long-horizon architecture. Its domain loop is complete rather than narrow. Progress is judged by management gates, not by feature counts or staged demos.

## 1. Four management gates

| Gate | Question | Evidence |
|---|---|---|
| **Model gate** | Can the enterprise be described without core code changes? | A new domain pack compiles and runs |
| **Execution gate** | Can authority, execution and accountability be separated in practice? | Every write has a command-bound Grant, a verification path and an audit trail |
| **Outcome gate** | Does the system improve a real business outcome? | Before/after metrics with a verified business result |
| **Evolution gate** | Can the model change safely? | Compiled change, canary, rollback |

Passing a demo, a pilot or a vertical slice is not passing a gate.

## 2. Development stance

EOI does not use MVP stages as proof. The stance in [19 · Full development stance](19-full-development-stance.md) applies: the whole loop is the unit of delivery, and every surface that claims a contract must implement it.

Work proceeds concurrently across five closure areas. They are not permission to ship a partial loop as "done":

1. **Kernel and model** — types, compiler, semantic runtime, immutable packages.
2. **Authority and execution** — command-bound Grants, model-version binding, EEP sessions, approval and delegation.
3. **Verification and accountability** — business-result verification, evidence, audit, outcome read models.
4. **Model evolution** — proposals, compiled change, canary and rollback.
5. **Interaction and workbench** — model-grounded views, projections and the declared interaction boundary.

## 3. Reference domain packs

Domain packs are evidence of model genericity, not product stages. The current tree carries clinic, manufacturing, retail, equipment-maintenance, sales-order and service-ticket packs. They exercise real PostgreSQL data, read-only connectors, role workspaces and grant-based writes through the same core.

Customer-to-Cash and inventory replenishment remain reference packs for transaction semantics, EEP and device execution. No pack is a pilot gate for the core.

## 4. Three layers of measurement

- **Execution metrics** — latency, success rate, retries, cost.
- **Operating metrics** — cycle time, throughput, quality, risk, cash impact.
- **Capability metrics** — maturity, coverage, substitutability, contribution to strategy.

A system that is fast but does not improve an operating metric has not succeeded. Execution success is not business success; only a verified business result counts as an outcome.

## 5. Anti-patterns

- "AI writes the ERP" — generation without compilation or accountability.
- "One universal JSON" — collapsing the three model layers.
- "Everything microservices" — distribution before boundaries are understood.
- "Low-code forms" — dynamizing structure but hard-coding behavior and operations.
- "Agent autonomy first" — execution before authorization and evidence.
- "Demo equals production" — mistaking a scripted path for a governed system.
- "Pilot equals proof" — treating one customer's data as architectural closure.

## 6. Open questions

1. How much model change can be automatically migrated without human review?
2. How should capability quality be priced when providers are heterogeneous?
3. What is the minimum accountability record for a regulated industry?
4. How can cross-enterprise capability networks share data without leaking advantage?
5. When should a module be extracted from the monolith?
6. How should AI-generated model proposals be evaluated for long-term maintainability?
7. What is the right unit of model ownership inside a large enterprise?
8. How can offline device execution remain safe under long disconnection?
9. How should model licensing and domain-pack markets work?
10. What evidence is sufficient to declare an agent "trusted" for a risk tier?

## 7. Decisions already made

- The core stays industry-agnostic.
- Models are immutable after publication.
- AI proposes; deterministic systems validate and execute.
- Every Grant binds an actor, entity, capability, command and model version.
- Accountability ends at a named human.
- Execution success and business verification are separate states.
- PostgreSQL is the system of record.
- Native deployment is supported without Docker.
- English is the default UI language; Chinese is a first-class alternate.

## 8. Current closure backlog

This is a working backlog, not a staged release plan. Items are closed only when code, API, tests and documentation agree.

1. Bind every Grant to one command and one model version; reject legacy ambiguity.
2. Enforce field-level authorization on every read and write path.
3. Complete the verification loop: `execution.verify`, verifier separation, business result.
4. Keep the Case surface scoped to its entity; enterprise context is labeled as context, not case evidence.
5. Declare the current interaction layer honestly in [20](20-web-workbench.md), or implement the [17](17-interaction-architecture.md) contracts.
6. Keep OpenAPI and the workbench API list in sync with implemented routes.
7. Keep domain-pack owners named humans and make goal accountability a blocking invariant.

## 9. How to tell we are on track

- A new domain pack can be added without touching core business code.
- Every production write has a command-bound Grant, an idempotency key and an audit record.
- A business result cannot be marked met without an independent verifier.
- A model change can be compiled, canaried, observed and rolled back.
- The workbench never presents tenant-level data as a Case result.
- An external developer can run the demo and understand the architecture from the English docs.

## 10. Status (2026-12-01)

The kernel, compiler, runtime, EEP, capability network, governance, commercial baseline and bilingual workbench are implemented and tested. The workbench is a first-party model-grounded renderer; it does not claim EOI-IL conformance. Tax/refund automation, self-service tenant signup, HSM adapters, automatic failover and cross-region active-active remain out of scope. Evidence lives in the test suite and acceptance tests in the current tree, not in deleted historical reports.
