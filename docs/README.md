# EOI Documentation

This directory contains the English design series, the maintained Chinese counterparts for the interaction series, and the Chinese foundational archive.

## English series

| Document | Topic | Primary readers |
|---|---|---|
| [00 · Management paradigm](en/00-management-paradigm.md) | Why EOI exists; six shifts, five ideas, seven principles, six-step loop | Everyone; read first |
| [01 · Architecture overview](en/01-architecture-overview.md) | Three cores, five layers, one adaptive loop, boundaries | Architects, product |
| [02 · Enterprise meta-model](en/02-enterprise-meta-model.md) | Eight model domains, core objects, relations, type system, three layers | Architects, backend |
| [03 · Model compilation and runtime](en/03-model-compilation-and-runtime.md) | Eight compiler stages, versions, release, runtime components, events | Architects, backend |
| [04 · Execution protocol (EEP)](en/04-execution-protocol-eep.md) | Provider, manifest, request, grant, session, result, event, accountability | Architects, integration |
| [05 · Capability architecture](en/05-capability-architecture.md) | Capability map, portfolio, maturity, gaps, network, scoring | Operations, product |
| [06 · Enterprise operating model](en/06-enterprise-operating-model.md) | Nine EOM domains, value-creation graph, generation and validation | Architects, operations |
| [07 · Runtime and device platform](en/07-runtime-and-device-platform.md) | Three execution environments, orchestration, devices, offline execution | Architects, delivery |
| [08 · Technology stack and engineering](en/08-tech-stack-and-engineering.md) | Language boundaries, modular monolith, data, configuration, non-goals | Tech leads |
| [09 · Roadmap and open questions](en/09-roadmap-and-open-questions.md) | Management gates, stages, metrics, anti-patterns, open questions | Decision makers |
| [10 · Product architecture blueprint](en/10-product-architecture-blueprint.md) | Seven product layers, eight module groups, dependencies, MVP | Product, architecture, engineering |
| [12 · Rule expression language](en/12-rule-expression-language.md) | ERL/1.0 implemented subset: syntax, types, paths, two-valued null semantics, errors | Architects, backend |
| [13 · Unified security architecture](en/13-unified-security-architecture.md) | Eight defense lines, control plane, enforcement, resilience | Architects, security |
| [14 · Security and governance specification](en/14-security-and-governance-spec.md) | Identity, policy, grant, risk, delegation, APIs and invariants | Architects, security, backend |
| [15 · Semantic closure](en/15-semantic-closure.md) | Seven semantic gaps: executable EOM, change sets, capability strategy, dynamic orchestration, AI privacy, multi-org/device/data, model-driven experience | Architects, backend, product |
| [16 · Interaction philosophy](en/16-interaction-philosophy.md) | Three worlds, three centers, six interaction spaces, nine primitives, epistemic transparency and interaction axioms | Everyone; product, design, architecture |
| [17 · Interaction architecture](en/17-interaction-architecture.md) | EOI-IL, intent / target / context, presentation and action contracts, AIR, EICS, EPDL, ICEP, renderer compatibility | Architects, frontend, backend |
| [18 · Interaction boundaries](en/18-interaction-boundaries.md) | Authority, epistemic, AI, client/server, data, model, proactive and rendering boundaries | Everyone; security, product, engineering |

## Interaction series (maintained bilingually)

The interaction documents are maintained in both languages. The English and Chinese editions are normative counterparts; they must be changed together.

| English | Chinese |
|---|---|
| [16 · Interaction philosophy](en/16-interaction-philosophy.md) | [16 · 交互哲学](zh/16-交互哲学.md) |
| [17 · Interaction architecture](en/17-interaction-architecture.md) | [17 · 交互架构](zh/17-交互架构.md) |
| [18 · Interaction boundaries](en/18-interaction-boundaries.md) | [18 · 交互边界](zh/18-交互边界.md) |

## Formal core

The formal contract lives outside the narrative series:

| Document | Topic |
|---|---|
| [Axioms](../spec/axioms.md) | Representation completeness, execution determinism, change accountability, five closures |
| [Semantics](../spec/semantics.md) | Executable subset, transitions, rules, events, evolution, projection, error taxonomy |
| [Self-model](../spec/self-model.md) | EOI described, compiled, verified and projected by EOI |
| [Evolution](../spec/evolution.md) | Strict closure, proof-bound change sets, authority boundary and model-space falsifier |
| [`self-model.json`](../spec/self-model.json) | Executable self-model package |
| [`self-model.script.json`](../spec/self-model.script.json) | Proof script executed by the reference interpreter and the in-memory runtime |
| [`self-model.change.json`](../spec/self-model.change.json) | Self-referential change set proved by `eoi-core evolve` |

Verification entry points:

```bash
go run ./cmd/eoi-core verify -list-invariants
go run ./cmd/eoi-core verify -all -strict
go run ./cmd/eoi-core verify -pack spec/self-model.json \
  -script spec/self-model.script.json -strict -witness artifacts/self-proof.json
go run ./cmd/eoi-core evolve -pack spec/self-model.json \
  -changeset spec/self-model.change.json -script spec/self-model.script.json -strict \
  -out artifacts/self-model.change.proof.json
go run ./cmd/eoi-core project -pack spec/self-model.json -role architect -out artifacts/self-projection.html
```

`verify` reports invariants I1–I8: compilation, authority, event contracts, projection, goal accountability, ERL differential, script determinism and reference/runtime trace equivalence. A completeness gap appears as `warn`; a hard failure appears as `fail`; a check that was not executed is `unchecked`, never silently `pass`. `-strict` turns `warn` and `unchecked` invariants into failures.


## Chinese archive and maintained counterparts

The foundational Chinese originals are in [`zh/`](zh/). They include:

- the foundational series `00`–`14`;
- the interaction series `16`–`18`, which is maintained bilingually alongside the English edition;
- the historical system replanning and execution reports `30`–`49` remain in git history but are not part of the current public archive;
- the original Chinese README.

The Chinese archive preserves the foundational design series. Historical status and acceptance evidence (`30`–`49`) remains in git history but is not maintained in the current tree. The English series is the maintained international entry point for documents `00`–`15`; the interaction series `16`–`18` is maintained in both languages, with the English and Chinese editions kept semantically aligned.

## Reading paths

### New to EOI

1. [00 · Management paradigm](en/00-management-paradigm.md)
2. [01 · Architecture overview](en/01-architecture-overview.md)
3. [10 · Product architecture blueprint](en/10-product-architecture-blueprint.md)
4. [08 · Technology stack](en/08-tech-stack-and-engineering.md)

### Implementing a domain pack

1. [02 · Enterprise meta-model](en/02-enterprise-meta-model.md)
2. [03 · Model compilation and runtime](en/03-model-compilation-and-runtime.md)
3. [04 · Execution protocol](en/04-execution-protocol-eep.md)
4. [06 · Enterprise operating model](en/06-enterprise-operating-model.md)

### Security review

1. [13 · Unified security architecture](en/13-unified-security-architecture.md)
2. [14 · Security and governance specification](en/14-security-and-governance-spec.md)
3. [04 · Execution protocol](en/04-execution-protocol-eep.md)

### Designing the interaction layer

1. [16 · Interaction philosophy](en/16-interaction-philosophy.md)
2. [17 · Interaction architecture](en/17-interaction-architecture.md)
3. [18 · Interaction boundaries](en/18-interaction-boundaries.md)
4. [Web interaction prototype](../prototype/web/README.md)

## Documentation conventions

- English documents use ASCII identifiers and fenced code blocks for schemas and examples.
- Chinese originals in `00`–`15` are preserved as a foundational archive and are not maintained line-by-line against the English edition; obvious contradictions carry an archive banner. Documents `16`–`18` are the exception: they are maintained bilingually and must be changed together.
- Cross-document references use section numbers from the English series.
- Status claims must cite a test, a gate result or a runbook; a design statement is not evidence of implementation.
