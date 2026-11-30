# 01 · Architecture Overview

> EOI is a system that can **run an enterprise model** — not a pre-wired application full of industry modules.
>
> **Chinese original:** [../zh/01-架构总纲.md](../zh/01-架构总纲.md)

The system has five technical layers and three inseparable cores: an enterprise model, an enterprise runtime and enterprise intelligence. Governance, security, audit and data consistency cut across all five layers rather than forming a sixth layer.

## 1. Three cores

| Core | Responsibility | What fails without it |
|---|---|---|
| **Enterprise Model** | Describe the structure, behavior and operating logic of an enterprise | The system becomes a modeling tool that cannot run |
| **Enterprise Runtime** | Execute transactions, flows, capabilities and UI from a published model | The system becomes configurable software that cannot adapt |
| **Enterprise Intelligence** | Understand the enterprise, generate models, find gaps, propose change | The system becomes a chat assistant without a reliable transaction base |

They are three capabilities of one system, not three products. They share one semantic foundation: model definitions, the type system, rule expressions, state-machine semantics and permission semantics.

Adaptation does **not** mean “let AI generate a configuration per customer.” That only replaces custom development with AI-assisted custom development. It means a single meta-model, a deterministic compiler and a general runtime let one system host different enterprise models — with changes that can be validated and rolled back.

## 2. Five layers

| Layer | Contents | Core question |
|---|---|---|
| **L1 Enterprise Model** | Meta-model, structural/behavioral/operational models, EOM | How is the enterprise described? |
| **L2 Enterprise Intelligence** | Understanding, model generation, gap detection, evolution | How do we understand and improve this enterprise? |
| **L3 Enterprise Orchestration** | Goals, capability discovery, task decomposition, dynamic orchestration, evaluation | How is operating capability organized? |
| **L4 Enterprise Execution** | EEP, business/AI/device runtimes, external connectors | How is execution performed safely? |
| **L5 Enterprise Infrastructure** | Data, events, storage, deployment, sync, keys, encryption, audit storage | How does it run reliably? |

Governance, security control, audit and data consistency cross all five layers. Drawing them as one layer reduces them to “an approval module.”

### 2.1 Relationship to the seven product layers

The product blueprint cuts the same architecture into seven layers: five technical layers plus Experience and Governance as horizontal layers.

| Product layer | Technical layer | Note |
|---|---|---|
| L1 Experience | Horizontal, across L3/L4 | Workspaces, Model Studio, mobile |
| L2 Enterprise Intelligence | L2 | Understanding, design, decision support, agents |
| L3 Operating Runtime | L3 | Goals, activities, tasks, orchestration, outcomes |
| L4 Capability & Execution | L4 | Capability network, providers, EEP, adapters |
| L5 Enterprise Model | L1 | EOM, three model layers, compilation, release |
| L6 Governance & Control | Horizontal, all layers | Security control plane, accountability, approval, audit |
| L7 Foundation & Infrastructure | L5 | Data, events, integration, edge, keys/encryption |

Use five layers internally for architecture and seven layers externally for product communication. Do not mix the numbering, and do not draw the seven layers as seven independent products.

### 2.2 Security control plane

Identity, policy, execution authorization, risk, data protection and trust form the **Security Control Plane**. It spans execution points in L4 and L5, appears as a control plane in product L6 Governance, and is enforced at each point by the Security Enforcement Plane.

Security is not a sixth layer or a ninth module group. It answers: *who, inside which boundary, under which policy, executed what, and did the result hold?*

## 3. One adaptive loop

```
Enterprise information and operating facts
        │ ① understand (L2)
        ▼
Enterprise model (structural / behavioral / operational)
        │ ② compile and validate (03)
        ▼
Model package (immutable, versioned, dependency-aware)
        │ ③ publish (human approval + canary)
        ▼
Runtime execution (L3 + L4)
        │ ④ business events and operating outcomes
        ▼
Outcome evaluation and gap detection (L2)
        │ ⑤ model-change proposal
        └──── back to ①, but must pass ② and ③ again
```

Three hard constraints:

1. **AI can only go as far as a proposal for production models.** It may generate models and suggest changes; production requires compiler validation and accountable human approval.
2. **Every model package is immutable.** After publication, change means a new version, never in-place mutation.
3. **Every business instance remembers the model version it was created under.** Upgrading a model does not rewrite historical transactions.

### 3.1 Six subsystems of the adaptive engine

| Subsystem | Responsibility |
|---|---|
| **Enterprise Discovery** | Understand industry, business model, organization and resources |
| **Business Understanding** | Identify objects, activities, relations and rules |
| **Model Generation** | Generate three-layer model and EOM drafts |
| **Model Validation** | Completeness, conflict, executability and EOM-level gaps |
| **Model Deployment** | Package, publish, canary and roll back |
| **Model Evolution** | Observe change, propose and validate model changes |

Understanding, generation and change are AI-led. Validation, publication and execution are deterministic-system-led.

## 4. What may be dynamic, what must be stable

This is the central engineering judgment for EOI.

| Content | Dynamic? | Control |
|---|---|---|
| Menus, pages, workspaces | Yes | Metadata-driven composition |
| Extension attributes of business objects | Yes | Type checking + model validation |
| Business processes and orchestration | Yes | Versioning + tests + canary |
| Capability composition | Yes | Authorization and runtime constraints |
| Business rules | Yes | Rule validation + owner confirmation |
| Finance, inventory and contract transaction mechanics | **Carefully** | Deterministic code, strict validation |
| Permissions and security boundaries | **Controlled** | Governance rules cannot be bypassed |
| Core data consistency | **No** | Database transactions and constraints |

**Models are dynamic; transaction semantics are stable.** If financial posting and inventory deduction are left to arbitrary model definitions, the product stops being an enterprise system and becomes a demo platform.

## 5. Two meanings of “runtime”

| Term | Meaning | Question | Document |
|---|---|---|---|
| **Execution runtime** | Business / AI / Device | Where does it run, under which consistency constraints? | 07 |
| **Runtime component** | Object / Behavior / Operational / Capability / Event / Governance / UI | Which platform component executes it? | 03 |

Execution runtime is a deployment dimension; runtime component is a logical dimension. Multiple components may share a process, but the device side must be a separate environment.

## 6. Six architectural boundaries

1. **Structure does not determine behavior.** A field existing does not mean it can be changed freely; behavior models and rules govern change.
2. **Behavior does not determine operating goals.** `ConfirmOrder` confirms an order; it does not decide whether the customer should be accepted.
3. **Operating activity never writes the business database directly.** It must go through registered commands and capability interfaces.
4. **AI is never the transaction executor.** AI may understand, plan, propose and request execution; transactions require a Grant and a deterministic handler.
5. **Models may change; transaction semantics must remain stable.** Changes affecting finance, inventory, contracts or permissions require compatibility analysis.
6. **All three model layers must be adaptive.** Dynamizing only the structural layer degrades into “traditional ERP plus dynamic forms.”

The sixth is the easiest to violate: many low-code platforms implement only the structural model, hard-code behavior and operations, and end up neither flexible nor reliable.

### 6.1 Three security boundaries

1. **Identity is not permission.**
2. **Capability is not authorization.**
3. **Successful execution is not a valid business outcome.**

## 7. What is inherited from v0.5

The rebuild is not a total rejection. The following remain:

- **Objective / Task / Capability / Grant / Accountability / Outcome** remain core operating objects.
- **Accountability cannot be transferred.** AI may be an actor, never an owner; the end of the accountability chain must be a natural person.
- **Three execution runtimes** — Business / AI / Device — with Go / Python / Rust language boundaries.
- **Device and peripheral platform** — central registry plus on-site local agent; offline execution bounded by Grant and time window.
- **Determinism first** — LLMs do not write the transaction database; long-running, strongly consistent, compliance-sensitive work uses deterministic paths.

The old “ten-layer architecture” and “six engines” are no longer the main line; their responsibilities are absorbed into the five layers and seven runtime components. Object DDL is no longer the core; model-definition tables and runtime-instance tables become the data backbone.

## 8. Scope of this document

**In scope:** the main line, terminology and boundaries that give the rest of the series a shared coordinate system.

**Out of scope:** detailed industry models, a promise that the compiler can automatically handle arbitrary migrations, pricing and commercial model.

**Method:** close the *model → compile → run* chain before adding intelligence. In a system whose chain is not closed, stronger AI makes the system more dangerous, not more useful.
