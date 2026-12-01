# 10 · Product Architecture Blueprint

**Chinese original:** [../zh/10-产品架构蓝图.md](../zh/10-产品架构蓝图.md)

The product is one system with seven layers and eight module groups. The layers explain what a user experiences; the module groups explain who owns each responsibility. Neither is a list of independent products.

## 1. One principle, six parts

Everything serves one principle: **the enterprise model is the product’s source of truth**. The six parts are model, runtime, capability network, execution protocol, governance and outcome. Remove any one and the product becomes either a modeling tool, a workflow engine or an ungoverned agent platform.

## 2. Seven product layers

| Layer | Contents |
|---|---|
| **L1 Experience** | Cockpit, workspaces, Model Studio, admin UI, mobile |
| **L2 Enterprise Intelligence** | Understanding, analysis, planning, forecasting, optimization, agents |
| **L3 Operating Runtime** | Objectives, activities, tasks, orchestration, outcomes |
| **L4 Capability & Execution** | Capability network, provider registry, EEP, adapters |
| **L5 Enterprise Model** | EOM, structural/behavioral/operational models |
| **L6 Governance & Control** | Security control plane, accountability, approval |
| **L7 Foundation & Infrastructure** | Database, events, runtime infrastructure, integration, edge, keys |

### 2.1 Relationship to the five technical layers

The five technical layers are the internal architecture; the seven product layers are the external product narrative. L1 and L6 are horizontal; L2–L5 map to technical L2–L4; L7 maps to technical L5.

### 2.2 Three architecture decisions

1. One model platform serves all domains.
2. One execution protocol serves human, agent, software, external service and device.
3. Governance is a control plane, not a module bolted onto one workflow.

## 3. Eight module groups

### 3.1 Enterprise Model Platform

EOM authoring, structural/behavioral/operational models, compiler, package registry, release, canary and rollback. It owns model semantics and never executes business transactions.

### 3.2 Enterprise Operating Runtime

Objectives, key results, activities, tasks, dependencies, orchestration plans, replanning and outcome evaluation. It turns goals into executable work but does not execute provider-specific actions.

### 3.3 Capability Network

Capability definitions, providers, manifests, bindings, quality/cost metrics, gaps and portfolio decisions. It answers *who can do it* and *how well*.

### 3.4 EEP Execution Platform

Execution requests, grants, sessions, results, events, accountability records and adapters. It is the only path from intent to execution.

### 3.5 Enterprise Intelligence Platform

Enterprise understanding, document extraction, model drafting, operating analysis, forecasting, agent runtime and LLM gateway. It proposes; it does not publish or commit.

### 3.6 Governance & Accountability Platform

Identity, policy, authorization, risk, data protection, trust, approval, delegation, audit and dispute handling. It is the security and accountability control plane.

### 3.7 Enterprise Data & Integration Platform

Data contracts, connectors, synchronization, lineage, event storage, access control and integration gateway. It makes external systems usable without surrendering their authority.

### 3.8 Experience Platform

Workspaces, role-based projections, forms, lists, actions, Model Studio and mobile. It renders model metadata and server decisions; it does not decide permissions.

## 4. Dependencies and boundaries

### 4.1 Main dependency chain

```
Model Platform → Operating Runtime → Capability Network → EEP → Adapters
                      ↓                    ↓
               Intelligence Platform   Governance Plane
                      ↓
               Experience Platform
```

### 4.2 Responsibility boundaries

| Concern | Owner |
|---|---|
| Model semantics | Model Platform |
| Goal and task orchestration | Operating Runtime |
| Provider selection | Capability Network |
| Authorization and execution | EEP + Governance |
| Business transaction | Behavior Runtime |
| Data contract and sync | Data & Integration |
| Projection and interaction | Experience Platform |

### 4.3 Call conventions

- **Command API** requests a state change.
- **Query API** reads data owned by a module.
- **Domain event** publishes a fact that already happened.
- **Internal service interface** is a controlled in-process call, not a public API.

Modules do not read each other’s tables. Cross-module state moves through commands, queries and events.

## 5. Unified data architecture

### 5.1 Six data classes

Model definitions, runtime instances, events, audit records, projections and configuration.

### 5.2 Logical partitions

Definition schema, tenant data schema, event/audit schema and operational metadata. Tenant data is protected by RLS.

### 5.3 Three structures that must stay separate

Model definition, runtime instance and event history. Collapsing them makes versioning, audit and replay impossible.

### 5.4 Storage by nature

Transactional data in PostgreSQL; large documents and evidence in object storage with references; metrics in a time-series store when scale requires it; search indexes as derived projections.

## 6. Unified data flow

```
external fact → connector → data contract → event → projection
                                  ↓
                           operating runtime
                                  ↓
                         execution request/grant
                                  ↓
                              result/evidence
                                  ↓
                            outcome/metric
```

### 6.1 Task success is not business success

The flow distinguishes technical completion, task output and verified business outcome. Only the last counts as an operating result.

## 7. Technology and deployment

### 7.1 Deployment

Native systemd + nginx + PostgreSQL by default; containerization is optional, not required. HA uses streaming replication, WAL archiving and PITR.

### 7.2 Technology split

Go for core/runtime/API; Python for intelligence; Rust for edge/high-assurance; TypeScript for experience.

### 7.3 Code organization

Modular monolith with domain modules and explicit interfaces; extract services only when measurements justify it.

## 8. Model versions and transaction operation

### 8.1 Four version layers

Meta-model schema, definition, package and instance model version.

### 8.2 Three upgrade strategies

Compatible, migrating and breaking. Each has a different approval and rollout path.

## 9. Build roadmap and delivery scope

### 9.1 Six implementation orders

1. Kernel and model envelope.
2. Compiler and release.
3. Behavior runtime and EEP.
4. Operating runtime and capability network.
5. Governance, commercial baseline and UI.
6. Intelligence and model evolution.

The numbers are a dependency order, not a product scope. No order may bypass the model, authority or verification boundary of another, and no order is a slice that may ship with simulated semantics.

### 9.2 Delivery obligations and deferrals

Must: a complete enterprise loop across model, compiler, runtime, EEP, governance and experience, exercised with a real domain pack and a real PostgreSQL tenant; Grant-based execution; audit; role workspaces; model release and rollback; bilingual UI.
Defer: multi-region, self-service signup, tax automation, HSM, marketplace.

### 9.3 C2C full validation scope

Lead, opportunity, quote, order, fulfillment, invoice, payment, reconciliation, with evidence and metrics.

## 10. Three architecture decisions

### 10.1 Replacement or coordination/intelligence hub?

EOI is not a replacement for every system of record. It is the coordination and intelligence layer that understands the enterprise, orchestrates capabilities and governs execution across existing systems.

### 10.2 May AI modify models automatically?

AI may generate proposals. Production change requires compilation, approval and canary. Automatic publication is prohibited.

### 10.3 Does EOI need its own transaction engine?

It needs deterministic command execution and transactional guarantees, but it does not need to rebuild a general-purpose ERP accounting engine. It uses PostgreSQL transactions and explicit domain handlers.

## 11. Five systems and governance

The product connects five systems: people, AI agents, business software, external services and devices. Governance is the control plane that keeps all five inside authority, evidence and accountability boundaries.

## 12. Relationship to other documents

- 01 defines the technical layers.
- 02 defines the modeling language.
- 03 defines compilation and runtime.
- 04 defines execution.
- 05 defines capability.
- 06 defines the EOM.
- 13 and 14 define security and governance.
