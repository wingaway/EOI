# 16 · Interaction Philosophy: A Human Interface to Enterprise Intelligence

> Status: Normative design document.
>
> This document defines why EOI has its own interaction philosophy. The formal interaction language is specified in [17 · Interaction Architecture](17-interaction-architecture.md). The non-negotiable authority and epistemic boundaries are specified in [18 · Interaction Boundaries](18-interaction-boundaries.md).

## 1. The problem with an ERP-shaped interface

Traditional enterprise software begins with an assumption: the software already knows how the enterprise should run. The person is then asked to operate the software's model of the enterprise through menus, modules, documents, fixed workflows and buttons.

That interface is appropriate when the world has already been defined by the software. EOI begins elsewhere. EOI does not know whether the enterprise is a manufacturer, a retailer, a professional-services firm or a maintenance provider. It does not assume a particular organization chart, process catalog or industry vocabulary.

The interface therefore cannot be a pre-built enterprise world. It must be a medium through which a person can understand, express, shape, govern and evaluate an enterprise.

The design position is:

> **EOI Interface: a human interface to enterprise intelligence.**

It is neither an operating panel for a fixed enterprise application, nor a chat window that replaces every structured interaction, nor an autonomous operator that assumes responsibility for the enterprise.

## 2. Three worlds

EOI interaction connects three worlds that must remain distinguishable.

| World | What it contains | What it must not become |
|---|---|---|
| **Human World** | Purpose, values, judgement, intent, responsibility, authorization | A source of implicit authority for the machine |
| **Enterprise World** | Objects, relations, capabilities, activities, resources, rules, transactions, outcomes | A database that is assumed to be identical with reality |
| **Machine World** | Models, algorithms, agents, programs, protocols, data, devices and compute | A prerequisite that every user must understand |

The machine world may be complex. The interface must not force every user to learn that complexity. It must, however, preserve the ability to inspect the machine world when evidence, risk or accountability requires it.

## 3. Three centers, not one

Human-centered design is necessary but insufficient. If the interface only serves the current user, different users can form incompatible pictures of the same enterprise, or a local incentive can silently override an enterprise obligation.

EOI therefore uses three centers.

| Center | Question | What it contributes |
|---|---|---|
| **Human center** | Who is understanding and acting? | Intent, value judgement, responsibility |
| **Enterprise center** | What is being understood? | Shared model, facts, goals, rules, constraints |
| **Context center** | How should interaction happen now? | Task, state, authority, information need |

The relationship is:

- the human supplies purpose and value judgement;
- the enterprise model supplies shared semantics and operating constraints;
- the context determines what should be shown and what may be done at this moment.

The interface must help different responsibility holders collaborate on a shared enterprise understanding without pretending that all users have the same authority.

## 4. Six interaction spaces

The primary organization of the experience is not a functional department. It is the kind of cognitive or operating work a person is doing.

| Space | Human question | Typical work |
|---|---|---|
| **Understand** | What is the enterprise, what is happening, and why? | Enterprise cognition, operating state, relationship exploration, problem discovery |
| **Define** | What should this concept, rule, capability or responsibility mean? | EOM, structural, behavioral and operational definitions |
| **Organize** | How do we turn purpose into coordinated activity? | Objectives, capabilities, activities, plans and orchestration |
| **Execute** | What is actually being done, and what is blocking it? | Tasks, human-agent collaboration, execution monitoring, exception handling |
| **Evaluate** | Did the outcome meet the intention, and at what cost and risk? | Outcomes, performance, risk, accountability and evidence |
| **Evolve** | How should the enterprise change its model or way of operating? | Model evolution, capability evolution, enterprise learning |

These are stable interaction semantics, not six industry modules and not a mandatory six-step workflow. A chief executive may move from **Understand** to **Evaluate**. A model designer may begin in **Define** and end in **Evolve**. An operator may enter directly at **Execute**. The same enterprise object can be accessed from different cognitive angles.

## 5. Nine interaction primitives

EOI does not achieve unity through fixed pages. It achieves unity through a small, stable interaction language.

| Primitive | Human need | Typical output |
|---|---|---|
| **Understand** | Know what is true, what happened and why | Explanation, evidence, uncertainty, causal view |
| **Express** | Say what one wants, before it is formalized | Raw intent, constraints, preferences, attachments |
| **Define** | Give something a precise meaning and boundary | Definition draft, model change, rule |
| **Relate** | See how things depend on, affect or contradict each other | Relation graph, impact analysis, provenance |
| **Compose** | Organize people, capabilities, resources and tasks toward a purpose | Objective structure, plan, orchestration |
| **Control** | Set limits, permissions, approval conditions and stop conditions | Policy, grant request, restriction, revocation |
| **Act** | Make something happen in the real enterprise | Action request, execution session, command |
| **Evaluate** | Judge whether the result is adequate and why | Outcome assessment, verification, diagnosis |
| **Evolve** | Change the model, capability or operating approach | Change proposal, migration plan, release candidate |

The primitives form a loop rather than a linear pipeline:

```
Cognition      Understand · Express · Define · Relate
Organization   Compose · Control
Action         Act
Reflection     Evaluate · Evolve
               ↓
               New cognition and definitions
```

A user may act without first defining, or evaluate without having organized. The loop is a conceptual map, not a forced process.

## 6. Targets are references, not new business objects

Interaction needs a way to refer to what is being discussed without inventing a second enterprise data model. EOI uses eight interaction target types.

| Target | Meaning | Example |
|---|---|---|
| **Entity** | A particular thing | Customer, equipment, contract |
| **Concept** | A shared abstract idea | Effective customer, delivery risk |
| **Relation** | A connection between things | Customer-to-order, supplier-to-risk |
| **State** | A condition at a point in time | Order confirmed |
| **Event** | Something that has happened | Payment received |
| **Objective** | A desired outcome | Reduce delivery lead time |
| **Plan** | An arrangement to achieve an objective | New fulfillment plan |
| **Evidence** | A basis for judgement | Transaction record, audit trail |

These are interaction-layer references. They do not replace the structural, behavioral or operational model. A concept mentioned in conversation does not become a formal enterprise concept until it is defined and accepted through the appropriate governance process.

Targets may be single objects, collections, queries or composites. A dynamic collection must retain its query definition, evaluation time and scope. An action must re-resolve the collection against the current state; a result computed days ago is not a valid set of objects for a new transaction.

## 7. Four modes of interaction

Natural language is the entry point for intent, but it is not the only interaction form.

| Mode | Best for | Not sufficient for |
|---|---|---|
| **Natural language** | Ambiguous intent, exploration, explanation, negotiation | Precise rule editing, high-risk confirmation |
| **Structured interaction** | Definitions, forms, rules, permissions, approvals | Open-ended discovery |
| **Visual intelligence** | Relations, trends, dependencies, geographic or temporal patterns | Exact legal wording or numerical input |
| **Direct manipulation** | Selecting, arranging, comparing, simulating | Establishing authority or proving a fact |

The interface must allow a user to move between these modes without losing the interaction context. A sentence can open a relationship graph; the graph can open a definition editor; the editor can produce a change proposal; the proposal can enter a governance flow. The medium changes; the target, context and authority remain traceable.

## 8. Epistemic transparency

An enterprise model is not the same thing as enterprise reality. It contains explicit facts, observations, inferences, imported records and standard knowledge. The interface must never collapse these into one visual language.

| Epistemic status | Interface expression | What the user may do |
|---|---|---|
| **Explicit** | Confirmed by the enterprise | Inspect, modify through a governed change |
| **Observed** | Derived from a data source or device | Inspect source, time, completeness and quality |
| **Inferred** | Produced by analysis or a model | Challenge, correct, confirm or reject |
| **Imported** | Received from an external system | Verify, map, reconcile |
| **Standard** | General or industry knowledge | Adopt, adapt, reject |

Every material claim should be able to answer:

- What is the source?
- When was it true?
- Is it complete?
- What transformation produced it?
- Is it confirmed by the enterprise?
- How confident is the system, and what would change the conclusion?

Confidence is not authority. A high-confidence inference that a payment should be made does not constitute a decision or an authorization to pay.

## 9. Proposal, decision, authorization, execution and verification

EOI separates five things that conventional AI interfaces often merge into one confirmation button.

| Layer | Question | Who or what acts |
|---|---|---|
| **Intelligence** | What is possible, likely or advisable? | Analysis, models, agents |
| **Decision** | Should this be done? | A person or a governed decision mechanism |
| **Authorization** | Who may do what, for which object, under which limits and until when? | The authorization system and accountable human authority |
| **Execution** | Did the action actually run? | Runtime, agent, software or device |
| **Verification and accountability** | Did the real outcome occur, and who is responsible? | Business evidence, audit and accountability |

A UI may present all five, but it must not turn one into another. "Confirm analysis" is not "approve payment". "Allow an agent to create an order" is not "allow the agent to confirm the order". "The execution session completed" is not "the business outcome is verified".

## 10. Progressive complexity and representation neutrality

Enterprise work is complex. Users should not have to learn the internal names of model packages, execution sessions, capability manifests or runtime policies before they can express a goal.

The interface uses progressive disclosure.

| Level | Audience | Interaction depth |
|---|---|---|
| **Intent** | Any responsibility holder | Natural language, goals, constraints |
| **Decision** | Managers and accountable roles | Options, impact, trade-offs, evidence |
| **Control** | Authorizers and governance roles | Permissions, limits, risk, approval |
| **Model** | Enterprise architects | Objects, relations, rules, compilation |
| **Technical** | Developers and operators | APIs, schemas, runtime, logs |

Progressive disclosure is not concealment. A concise view must still provide a path to the evidence, risk, authorization scope and material assumptions behind a consequential decision.

Representation is also neutral. The same enterprise meaning may be expressed as text, a table, a chart, a network, a timeline, a map or a simulation. The choice is determined by the information and the cognitive task, not by the industry label.

## 11. Responsive and proactive modes

EOI can respond to a human request and can also observe, notify, recommend and — only within a valid pre-authorization — act.

| Mode | Behavior | Required boundary |
|---|---|---|
| **Responsive** | The human asks; EOI interprets, presents and proposes | Normal authority checks |
| **Proactive observe** | EOI monitors within authorized data scope | Data-purpose and access policy |
| **Proactive notify** | EOI raises a relevant signal to the right responsibility holder | Relevance policy and notification limits |
| **Proactive recommend** | EOI proposes an option or plan | No business execution |
| **Proactive execute** | EOI executes within a pre-authorized envelope | Explicit scope, limits, expiry, idempotency, stop conditions and audit |

Proactive behavior must not become notification flooding or invisible autonomy. The system should surface fewer, better signals, with evidence and a clear statement of what it is asking the human to decide.

## 12. Eight interaction axioms

These axioms are part of EOI's design contract, not optional visual preferences.

| Axiom | Meaning |
|---|---|
| **1. Human primacy** | The human is the subject of value judgement and real-world responsibility. |
| **2. Enterprise neutrality** | The interface does not presuppose an industry, size, organization or operating form. |
| **3. Intent orientation** | Human purpose is the starting point, not a menu tree. |
| **4. Cognitive transparency** | Facts, observations, inferences and proposals remain distinguishable. |
| **5. Progressive complexity** | Complexity is revealed according to the task, authority and risk. |
| **6. Governed agency** | Machine action is always bounded by permission, responsibility and risk. |
| **7. Reversible evolution** | Model and operational changes are reviewable, verifiable and traceable. |
| **8. Representation neutrality** | No single visual form owns the meaning of the enterprise. |

## 13. Relationship to the rest of EOI

The interaction layer is independent, but it is not sovereign.

| EOI layer | What it provides to interaction | What interaction may not do |
|---|---|---|
| **Enterprise model** | Object semantics, states, commands, rules, goals, relations | Invent a parallel business object model |
| **Compiler and release** | Validated, versioned and proof-bound model packages | Publish an unproven production model |
| **Capability network** | Available capabilities, providers, quality and cost | Pretend a capability exists because a user asked for it |
| **EEP and runtime** | Execution sessions, grants, events and evidence | Execute a business transaction directly from the UI |
| **Governance** | Identity, policy, authorization, risk, approval and audit | Treat a visual confirmation as a grant |
| **Evidence and audit** | Provenance, traceability and accountability | Present an inference as a verified fact |

The interaction architecture is the layer that turns these systems into a humanly understandable and governable experience. It is not another enterprise model, another runtime or another source of authority.

## 14. Consequences for the product

The following consequences are mandatory for every EOI surface.

1. The primary entry point is an intent workspace, not a module menu.
2. Stable navigation may exist, but it exposes interaction spaces and direct object access, not industry functions.
3. The same object may have different contextual presentations; it must not have different meanings.
4. Every material statement carries an epistemic status and a path to evidence.
5. A proposal cannot become a decision by visual emphasis alone.
6. A decision cannot become an authorization by clicking a button.
7. An execution result cannot become a verified outcome without business evidence.
8. AI may generate a presentation specification, not arbitrary production code.
9. A registered component may emit declared interaction events, not execute business commands.
10. Enterprise differences are expressed through models, presentation profiles and governed extensions, not through per-industry core UI forks.

## 15. Non-goals

EOI's interface is not:

- an ERP dashboard with a chat box added;
- a pure conversational assistant that forces every structured task into prose;
- a low-code page builder that lets arbitrary code enter production;
- an autonomous operator that decides enterprise purpose;
- a visual layer that hides evidence behind a simplified summary;
- a universal industry UI that hard-codes sales, finance, procurement or manufacturing as primary navigation.

The measure of the interface is not how many screens it contains. It is whether a person can understand the enterprise, express intent, shape the model, govern action, evaluate outcomes and evolve the enterprise without losing meaning, evidence or accountability.
