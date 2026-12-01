# 06 · Enterprise Operating Model (EOM)

**Chinese original:** [../zh/06-企业经营模型-EOM.md](../zh/06-企业经营模型-EOM.md)

The Enterprise Operating Model describes *how a particular enterprise makes money, delivers value and organizes itself*. The meta-model supplies the language; the EOM is the enterprise-specific content expressed in that language.

## 1. Definition

An EOM is a versioned, validated model of an enterprise’s strategy, market, value proposition, business model, value-creation logic, capability architecture, operating structure, governance and performance evolution. It answers eight questions:

1. Why does the enterprise exist?
2. Whom does it serve?
3. What value does it promise?
4. How does it earn money?
5. How does it create and deliver value?
6. What capabilities must it have?
7. Who is accountable for what?
8. How does it measure and evolve?

## 2. Nine model domains

| # | Domain | Content |
|---|---|---|
| 1 | **Strategic Model** | Mission, vision, strategic direction, goals, operating constraints |
| 2 | **Market & Customer Model** | Markets, customer segments, needs, competition, positioning |
| 3 | **Value Proposition Model** | Products, services, customer value, differentiation |
| 4 | **Business Model** | Revenue, cost, pricing, transaction model, commercial relations |
| 5 | **Value Creation Model** | Procurement, R&D, production, sales, delivery, service |
| 6 | **Capability Architecture** | Required capabilities and composition (see 05) |
| 7 | **Operating Structure** | Accountability units, activities, resources, locations, collaboration |
| 8 | **Governance Model** | Authority, accountability, rules, risk, compliance, control |
| 9 | **Performance & Evolution Model** | Metrics, outcomes, feedback, optimization, model evolution |

## 3. From business model to executable model

A business model describes how value is created and captured. An EOM makes it executable by linking each element to objects, activities, capabilities, providers, metrics and accountability.

Example: a cross-border trading company.

| Layer | Question | Example |
|---|---|---|
| Value-creation logic | How does it make money? | Buy in Asia, sell in Europe/US, earn margin and service fees |
| Operating activities | What does it actually do? | Market research, customer development, supplier development, procurement, quoting, order management, inventory, logistics, collection |
| Capability requirements | What must it be able to do? | Market analysis, supplier management, procurement decisions, order management, logistics coordination, credit risk |
| Execution organization | Who does what? | Humans judge, agents analyze, software transacts, partners handle logistics and finance |
| Operating model | How does the system run? | Objects, state machines, commands, rules, tasks, bindings, grants, events, outcomes |

## 4. Value Creation Graph

### 4.1 Six node types

Outcome, activity, capability, resource, actor and evidence.

### 4.2 Eight relation types

`achieves`, `requires`, `performed_by`, `consumes`, `produces`, `evidenced_by`, `depends_on`, `owns`.

### 4.3 Graph versus process

A process says *in what order work normally happens*. A value-creation graph says *why the work exists and what value it produces*. EOI keeps both: processes for repeatable execution, the graph for adaptation and gap analysis.

## 5. Relationship to the three model layers

- The **strategic and business-model** domains inform the operational model.
- The **value-creation and capability** domains reference behavioral commands and structural objects.
- The **governance and performance** domains attach policy, accountability and metrics to both.
- The EOM never redefines structural objects or behavioral commands; it composes them.

## 6. Four-level generation mechanism

1. **Understand** the enterprise from documents, interviews, systems and operating facts.
2. **Draft** the EOM using templates and analogies, with provenance and confidence.
3. **Validate** completeness, consistency, executability and economic plausibility.
4. **Approve and compile** into an immutable package.

AI leads steps 1–2; deterministic validation and human approval lead steps 3–4.

## 7. EOM package

The package contains the nine domains, the value-creation graph, capability requirements, operating structure, governance declarations, metrics, assumptions, provenance, confidence and validation evidence. It compiles together with the structural, behavioral and operational models.

## 8. Source, confidence and approval

Every EOM assertion records its source (document, interview, system, inference), confidence, author and approval state. Low-confidence assumptions are visible, not hidden in prose. A model built on guesses must say so.

## 9. EOM-level validation

Beyond structural validity, the EOM is checked for:

- strategic goals without capabilities or owners;
- capabilities without providers or budgets;
- value-creation steps without outputs or evidence;
- revenue without a corresponding customer and transaction model;
- cost or risk assumptions that contradict the operating structure;
- accountability gaps across the value chain.

## 10. Two AI modes

- **Understanding mode** — read the enterprise, extract entities and relations, identify gaps, ask questions.
- **Generation mode** — draft models and change proposals, always marked as proposals with provenance.

Neither mode may publish to production.

## 11. Five kinds of business change

Model change, capability change, organization change, process change and technology change. Each has a different impact path and approval requirement; they must not be collapsed into “a new version.”

## 12. Five views

Executive view (goals, outcomes, risk), operating view (activities, tasks, bottlenecks), capability view (portfolio, gaps, providers), governance view (authority, risk, audit) and evolution view (change proposals, history, evidence).

## 13. EOM delivery baseline: Customer-to-Cash

The complete operating loop covers lead → opportunity → quote → order → fulfillment → invoice → payment → reconciliation. It exercises structural objects, behavioral commands, operational goals, capability providers, grants, events, evidence and metrics end to end.

## 14. Closing principle

An EOM is not a strategy document. It is a compiled, executable, versioned description of how the enterprise operates — and it is only as good as the evidence and accountability attached to it.
