# 09 · Roadmap and Open Questions

**Chinese original:** [../zh/09-演进路线与开放问题.md](../zh/09-演进路线与开放问题.md)

EOI is a long-horizon architecture. Its domain loop is complete rather than narrow; the roadmap is organized around management gates, not feature counts.

## 1. Four management gates

| Gate | Question | Evidence |
|---|---|---|
| **Model gate** | Can the enterprise be described without core code changes? | A new domain pack compiles and runs |
| **Execution gate** | Can authority, execution and accountability be separated in practice? | Every write has a Grant and an audit trail |
| **Outcome gate** | Does the system improve a real business outcome? | Before/after metrics on a pilot |
| **Evolution gate** | Can the model change safely? | Compiled change, canary, rollback |

Passing a demo is not passing a gate.

## 2. Five stages

1. **Kernel** — types, compiler, runtime, persistence, audit.
2. **Closed loop** — one end-to-end domain (Customer-to-Cash) with real commands and evidence.
3. **Pilot** — one real enterprise, real data, real accountable owner.
4. **Commercial baseline** — tenancy, billing, OIDC, HA, backup, preflight.
5. **Adaptive enterprise** — model evolution, capability network, device execution and multi-domain packs.

## 3. Current main line and historical delivery chain

### 3.0 Current main line: clinic pilot → production hardening

The current pilot is a dental clinic operating loop: patient, appointment, treatment plan, consumables, settlement and follow-up. It exercises real PostgreSQL data, read-only connectors, role workspaces and grant-based writes.

### 3.1 Customer-to-Cash (historical: validate model and transaction)

Lead → opportunity → quote → order → fulfillment → invoice → payment → reconciliation. This remains the reference pack for transaction semantics.

### 3.2 Inventory count and replenishment (historical: validate EEP and devices)

Count → discrepancy → replenishment proposal → approval → purchase → receipt. This validated device execution, offline Grants and compensation.

### 3.3 Scenario selection criteria

Choose scenarios with measurable outcomes, real data, an accountable owner, bounded scope and a clear system of record. Avoid scenarios whose main complexity is organizational politics or uncontrolled master data.

## 4. Three layers of measurement

- **Execution metrics** — latency, success rate, retries, cost.
- **Operating metrics** — cycle time, throughput, quality, risk, cash impact.
- **Capability metrics** — maturity, coverage, substitutability, contribution to strategy.

A system that is fast but does not improve an operating metric has not succeeded.

## 5. Anti-patterns

- “AI writes the ERP” — generation without compilation or accountability.
- “One universal JSON” — collapsing the three model layers.
- “Everything microservices” — distribution before boundaries are understood.
- “Low-code forms” — dynamizing structure but hard-coding behavior and operations.
- “Agent autonomy first” — execution before authorization and evidence.
- “Demo equals production” — mistaking a scripted path for a governed system.

## 6. Open questions

1. How much model change can be automatically migrated without human review?
2. How should capability quality be priced when providers are heterogeneous?
3. What is the minimum viable accountability record for a regulated industry?
4. How can cross-enterprise capability networks share data without leaking advantage?
5. When should a module be extracted from the monolith?
6. How should AI-generated model proposals be evaluated for long-term maintainability?
7. What is the right unit of model ownership inside a large enterprise?
8. How can offline device execution remain safe under long disconnection?
9. How should model licensing and domain-pack markets work?
10. What evidence is sufficient to declare an agent “trusted” for a risk tier?

## 7. Decisions already made

- The core stays industry-agnostic.
- Models are immutable after publication.
- AI proposes; deterministic systems validate and execute.
- Accountability ends at a named human.
- PostgreSQL is the system of record.
- Native deployment is supported without Docker.
- English is the default UI language; Chinese is a first-class alternate.

## 8. Next six steps

1. Stabilize the clinic pilot and publish its evidence.
2. Complete production preflight and operational runbooks.
3. Expand the English documentation and developer onboarding.
4. Harden the model compiler and compatibility analysis.
5. Improve capability scoring and provider fallback.
6. Run a second domain pack through the same core without forking it.

## 9. How to tell we are on track

- A new domain pack can be added without touching core business code.
- Every production write has a Grant, an idempotency key and an audit record.
- A model change can be compiled, canaried, observed and rolled back.
- Operating metrics improve on a real pilot.
- An external developer can run the demo and understand the architecture from the English docs.

## 10. Status (2026-11-30)

The kernel, compiler, runtime, EEP, capability network, governance, commercial baseline and bilingual UI are implemented and tested. The project is a production-capable foundation, not a complete SaaS: tax/refund automation, self-service tenant signup, HSM adapters, automatic failover and cross-region active-active remain out of scope. See the status reports in `docs/zh/30`–`49` for detailed evidence.
