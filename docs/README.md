# EOI Documentation

This directory contains the English design series and the complete Chinese archive.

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
| [12 · Rule expression language](en/12-rule-expression-language.md) | ERL/1.0 syntax, types, paths, three-valued logic, errors | Architects, backend |
| [13 · Unified security architecture](en/13-unified-security-architecture.md) | Eight defense lines, control plane, enforcement, resilience | Architects, security |
| [14 · Security and governance specification](en/14-security-and-governance-spec.md) | Identity, policy, grant, risk, delegation, APIs and invariants | Architects, security, backend |
| [15 · Semantic closure](en/15-semantic-closure.md) | Seven semantic gaps: executable EOM, change sets, capability strategy, dynamic orchestration, AI privacy, multi-org/device/data, model-driven experience | Architects, backend, product |

## Formal core

The formal contract lives outside the narrative series:

| Document | Topic |
|---|---|
| [Axioms](../spec/axioms.md) | Representation completeness, execution determinism, change accountability, five closures |
| [Semantics](../spec/semantics.md) | Executable subset, transitions, rules, events, evolution, projection, error taxonomy |
| [Self-model](../spec/self-model.md) | EOI described, compiled, verified and projected by EOI |
| [`self-model.json`](../spec/self-model.json) | Executable self-model package |

Verification entry points:

```bash
go run ./cmd/eoi-core verify -all
go run ./cmd/eoi-core project -pack spec/self-model.json -role architect -out artifacts/self-projection.html
```


## Chinese archive

The Chinese originals are in [`zh/`](zh/). They include:

- the foundational series `00`–`14`;
- the historical system replanning and execution reports `30`–`49` remain in git history but are not part of the current public archive;
- the original Chinese README.

The Chinese archive preserves the design history, including status reports and acceptance evidence. The English series is the maintained international entry point. Where the two differ in emphasis, the English document describes the current architecture; the Chinese original records how it evolved.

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

## Documentation conventions

- English documents use ASCII identifiers and fenced code blocks for schemas and examples.
- Chinese originals are not edited to match the English edition; they are the historical record.
- Cross-document references use section numbers from the English series.
- Status claims must cite a test, a gate result or a runbook; a design statement is not evidence of implementation.
