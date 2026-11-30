# 05 · Capability Architecture and Composition

**Chinese original:** [../zh/05-能力架构与组合.md](../zh/05-能力架构与组合.md)

Capability is the organizing unit of EOI. It is not a department, a job title, a software module or an agent. A capability is a repeatable ability to produce a defined operating result, delivered by a person, agent, software system, device, external partner or combination.

## 1. Three concepts

| Concept | Meaning |
|---|---|
| **Capability Definition** | What ability is required, with inputs, outputs, constraints and quality criteria |
| **Capability Provider** | Who or what can deliver it, with a manifest and observed performance |
| **Capability Binding** | The governed link that allows a provider to serve a requirement in a context |

A definition can have many providers; a provider can serve many definitions. Binding is where policy, cost, quality and availability meet.

## 2. Four layers of the capability map

1. **Enterprise capability map** — the capabilities the enterprise needs to execute its strategy.
2. **Capability portfolio** — which capabilities are owned, rented, partnered, automated or missing.
3. **Capability network** — supply, demand, dependency and substitution relations among providers.
4. **Execution bindings** — which provider is selected for a specific request, under which constraints.

## 3. Generic capability framework

A capability should be describable without industry vocabulary: analyze, decide, execute, verify, coordinate, sense, move, record, settle, govern. Industry packs specialize these primitives; the core does not acquire industry branches.

## 4. The map is not an industry template

An industry template lists what a typical company in that industry does. A capability map describes what *this* enterprise must be able to do to execute *its* strategy. Two clinics with different positioning need different capability portfolios even though both are in healthcare.

## 5. Six inputs to enterprise understanding

1. Strategy, goals and constraints.
2. Business model and value-creation logic.
3. Organization, roles and accountability.
4. Processes, transactions and systems.
5. Resources, equipment, data and partners.
6. Performance, risk and pain points.

## 6. Capability derivation

Derivation moves from goals to required outcomes, from outcomes to activities, from activities to capabilities, and from capabilities to providers. Each step produces a traceable record: why this capability is required, which goal it serves and what happens if it is missing.

## 7. Capability Portfolio Record

For each capability: definition, owner, providers, maturity, criticality, current performance, cost, risk, dependencies, substitution options and investment decision. The portfolio is a living operating artifact, not a one-time consulting slide.

## 8. Maturity L1–L5

| Level | State |
|---|---|
| L1 | Ad hoc; depends on individual heroics |
| L2 | Defined; repeatable with documented method |
| L3 | Measured; performance and quality are observable |
| L4 | Managed; capacity, risk and cost are actively governed |
| L5 | Optimizing; the capability evolves from outcome feedback |

## 9. How capabilities are acquired

Build, buy, partner, automate, augment or outsource. The decision considers strategic differentiation, criticality, time, cost, risk, data sensitivity and reversibility. Not every capability should be owned; not every capability may be outsourced.

## 10. Capability gaps

A gap is the difference between required and available capability, expressed as outcome, capacity, quality, cost, risk or speed. A gap must have a closure option and an owner. “Hire someone” is only one option; automation, process redesign, partnership and scope change are others.

## 11. Investment decisions

Investment follows criticality and gap severity, not departmental lobbying. The portfolio view exposes duplication, single points of failure and capabilities that are expensive but non-differentiating.

## 12. Accountability organization and capability network

Every capability has an accountable owner even when execution is distributed. The owner is responsible for definition, provider quality, risk and outcomes. The network records dependencies; the accountability model records who answers when the network fails.

## 13. Data entities

Capability Definition, Capability Version, Provider, Manifest, Binding, Capability Metric, Capability Gap, Portfolio Decision and Network Edge. All are tenant-scoped and versioned.

## 14. Enterprise Capability Intelligence

The intelligence layer observes execution, cost, quality, demand and outcomes; identifies underused, overused, missing or failing capabilities; and proposes portfolio changes. Proposals go through the same validation and approval path as model changes.

## 15. Capability scoring

Score dimensions include outcome quality, reliability, latency, cost, capacity, compliance, evidence quality and substitutability. Security trust is scored separately by the security plane. A provider that is fast but unverifiable is not a high-quality provider for a regulated outcome.

### 15.1 Implemented execution

The running kernel supports capability definitions, provider manifests, bindings, execution routing, quality/cost evidence and binding validity. Capability execution is mediated by EEP and recorded in the audit chain.

### 15.2 Write capabilities and compensation

Write capabilities require stronger authorization and idempotency. When a multi-step business action fails midway, the runtime executes registered compensation actions and records the compensation evidence; it does not pretend the original action never happened.

## 16. Implementation order

1. Define the capability vocabulary and identifiers.
2. Register providers and manifests.
3. Bind capabilities to goals and activities.
4. Observe execution quality and cost.
5. Identify gaps and propose portfolio changes.
6. Only then optimize the network across providers.
