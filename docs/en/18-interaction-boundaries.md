# 18 · Interaction Boundaries: Authority, Epistemics and Action

> Status: Normative boundary document.
>
> This document defines what an EOI interface must never blur. It applies to every renderer, API, agent, connector and extension. The interaction philosophy is in [16 · Interaction Philosophy](16-interaction-philosophy.md); the architecture and standards are in [17 · Interaction Architecture](17-interaction-architecture.md).

## 1. The five non-negotiable boundaries

| Boundary | What it separates | What it forbids |
|---|---|---|
| **1. Expression and fact** | What a person says or wants vs what is true | Treating an utterance as enterprise evidence |
| **2. Cognition and definition** | What the system understands vs what the enterprise has accepted | Promoting an inference to a formal definition without confirmation |
| **3. Proposal and decision** | What may be advisable vs what has been decided | Letting a convincing recommendation become a decision |
| **4. Decision and authorization** | What should be done vs who may do it, within which limits | Treating approval of a plan as a grant to execute |
| **5. Execution and verified outcome** | An execution session completed vs the business result occurred | Reporting execution success as business success |

These boundaries are semantic, not cosmetic. No visual emphasis, role label, model confidence or agent autonomy may collapse them.

## 2. Epistemic boundary

Enterprise knowledge has different origins and different obligations.

| Status | Origin | UI obligation | Promotion rule |
|---|---|---|---|
| **Explicit** | Confirmed by the enterprise | Show as confirmed; link to the confirming authority | May be changed only through a governed change |
| **Observed** | Data source, sensor or transaction record | Show source, `as_of`, freshness, completeness and quality | Does not become explicit without confirmation |
| **Inferred** | Analysis, model or agent | Show inference basis, confidence and uncertainty | Must be challengeable, correctable and explicitly confirmable |
| **Imported** | External system | Show source system, mapping, import time and reconciliation state | Must be verified before use as a local fact |
| **Standard** | General or industry knowledge | Show provenance and applicability | Adoption is a local decision, not automatic truth |

Every material statement MUST carry one of these statuses. A UI MUST NOT use the same visual treatment for an observation and a confirmed fact.

Confidence is a property of an inference, not a permission. A 0.99 confidence payment recommendation is still a recommendation. A 0.60 confidence customer-risk inference is still subject to human review. Confidence MUST NOT be used to bypass a decision or authorization step.

### 2.1 Epistemic record

```json
{
  "claim_id": "claim_cash_001",
  "statement": "Cash conversion has deteriorated mainly because milestone billing lags delivery.",
  "status": "inferred",
  "confidence": 0.78,
  "sources": [
    {"ref": "ledger.ar.v1", "kind": "observed", "as_of": "2026-11-30T23:59:59+08:00"},
    {"ref": "delivery.events.v2", "kind": "observed", "as_of": "2026-11-30T23:59:59+08:00"}
  ],
  "basis": ["billing_lag", "mobilization_delay"],
  "uncertainties": ["two enterprise contracts excluded from the sample"],
  "confirmation": "not_confirmed"
}
```

## 3. Identity, participation, accountability, permission and grant

These are different concepts and MUST NOT be represented by one role label.

| Concept | Question | Authority |
|---|---|---|
| **Identity** | Who is this? | Identity service |
| **Participation** | In what capacity is this person participating now? | Interaction runtime, constrained by enterprise rules |
| **Accountability** | For what outcome is this person responsible? | Accountability model |
| **Permission** | What operation is allowed? | Security control plane |
| **Execution Grant** | What may this actor execute, on which object, under which limits and until when? | Authorization service / EEP |

A person MAY be a Designer of a plan without being allowed to publish the production model. A person MAY be a Decision Maker for an order without being allowed to approve a payment. A person MAY be an Observer of an execution without being allowed to cancel it.

The UI MUST display the current participation and the effective authority separately. A role name such as `admin` is not a substitute for a grant.

## 4. Proposal, decision, authorization, execution and verification

| Stage | Required artifact | What it proves | What it does not prove |
|---|---|---|---|
| **Proposal** | Analysis, option, plan or change set | A possible course of action | That it should be done |
| **Decision** | Decision record | An authorized decision body selected a course | That anyone may execute it |
| **Authorization** | Grant or approval with scope, limits and expiry | A bounded authority exists | That execution occurred |
| **Execution** | Execution session and events | The action was attempted or run | That the business outcome occurred |
| **Verification** | Business evidence and accountability record | The outcome is confirmed and attributable | That the original decision was wise |

A UI MUST show the current stage explicitly. It MUST NOT use an enabled primary button to imply that all stages are complete.

### 4.1 Action state machine

```
Proposed
  → Submitted
  → Validated
  → Authorization Pending
  → Authorized
  → Executing
  → Result Pending Verification
  → Completed / Failed / Rejected / Cancelled
```

`Completed` means the execution protocol reached a terminal state. It does not automatically mean the business result is verified. A separate verification state MUST exist for material outcomes.

## 5. AI boundary

AI is an intelligence participant, not the enterprise's value subject or transaction executor.

AI MAY:

- interpret intent and identify ambiguity;
- propose targets, patterns and presentation structures;
- analyze enterprise data within an authorized projection;
- propose options, plans and model changes;
- generate an EPDL specification for deterministic validation;
- explain evidence and uncertainty.

AI MUST NOT:

- generate arbitrary production HTML, JavaScript, SQL or API calls that bypass validation;
- create a formal enterprise fact from a conversation;
- create a grant or approval;
- execute a business command directly;
- hide material uncertainty or evidence behind a summary;
- change the production model without proof, approval and release.

An AI proposal MUST be identifiable as a proposal in the UI. The phrase “AI recommends” is not a decision record.

## 6. Client and server boundary

The browser is a rendering and interaction client. It is not a source of authority.

The client MAY display a permission state, an action button, a confirmation dialog and a progress indicator. The server MUST revalidate at execution time:

1. authenticated actor and tenant;
2. target identity and current state;
3. model package and command version;
4. data access scope;
5. grant existence, scope, expiry and revocation;
6. approval and separation-of-duties conditions;
7. idempotency key and replay status;
8. business rules and preconditions.

A client-supplied `action_id`, `tenant_id`, `target_ref`, `authorized` flag or approval flag is a claim. It is not evidence.

### 6.1 Action Contract is not a grant

An Action Contract says what the interface may request. A Grant says who may execute what. An Execution Session says what actually ran. These three artifacts MUST have separate identities and storage.

## 7. Data boundary

The renderer MUST receive an authorized data projection, not a raw database connection or an unrestricted dataset.

Data projection MUST enforce:

- tenant isolation;
- field-level authorization;
- row-level scope;
- purpose limitation;
- redaction of sensitive fields;
- provenance and source system;
- `as_of`, freshness and completeness;
- export and drill-down restrictions;
- audit of sensitive access.

The frontend MUST NOT receive a sensitive field and hide it with CSS. If a user may not see a field, the field must not be in the projection.

A chart, table, document preview, vector-search result, AI summary or export MUST obey the same data authority. Data visible in one view does not grant broader query rights in another.

## 8. Model boundary

Presentation metadata MAY describe how a model element is displayed: label, format, grouping, semantic type, editability and sensitivity.

Presentation metadata MUST NOT change:

- the object's identity or type;
- its state machine or command semantics;
- its rules or constraints;
- its permissions or grants;
- its relationships or cardinality;
- its release version or proof binding.

A model change proposed through the UI MUST become a change set, pass compilation and proof, and follow the approval and release path. The interaction layer MUST NOT write directly to a production model package.

## 9. Proactive boundary

| Level | Behavior | Required authority |
|---|---|---|
| **P0 Observe** | Monitor within authorized data scope | Data-purpose and access policy |
| **P1 Notify** | Raise a signal to a responsibility holder | Relevance and notification policy |
| **P2 Recommend** | Propose an option or plan | No business execution |
| **P3 Execute** | Execute within a pre-authorized envelope | Explicit scope, amount/quantity limit, expiry, allowed providers, idempotency, stop conditions and audit |

A proactive signal is not a decision. A recommendation is not an authorization. P3 execution MUST have a valid pre-authorization and MUST recheck conditions at execution time.

Proactive interaction MUST NOT become notification flooding. Relevance policy SHOULD consider enterprise impact, urgency, evidence quality, responsibility scope, duplicate handling and current attention load.

## 10. Rendering security boundary

The renderer MUST:

- accept only registered components and DSL versions;
- validate input data against schemas;
- reject arbitrary code, expressions, SQL, URLs and permission logic;
- enforce mandatory disclosures before high-risk authorization;
- isolate third-party extensions from application state and network access;
- block revoked components from new sessions;
- preserve a safe fallback when planning or compilation fails.

High-risk interfaces MUST NOT be simplified in a way that removes the transaction object, amount, risk, authorization scope, evidence or separation-of-duties information.

## 11. Reversibility and accountability

A model change, grant, execution or correction MUST be traceable to an actor, a time, a model version, a policy version and an evidence chain.

- A model release MUST support review, approval, publication and rollback.
- A grant MUST support expiry, revocation and usage accounting.
- An execution MUST support status, evidence and failure handling.
- A business correction MUST be a governed compensating action, not an edit that erases history.
- A UI action MUST produce an interaction event distinct from the business event and audit event.

Reversibility does not mean that every action is reversible. It means the system can explain what happened, what can be compensated and who is accountable.

## 12. Boundary checklist

Every screen, component and action MUST answer these questions before release.

1. What is the target, and which model version does it reference?
2. What is the epistemic status of each material claim?
3. What evidence and uncertainty are available?
4. Is this a proposal, a decision, an authorization, an execution or a verified outcome?
5. Who is participating, and what is their effective authority?
6. Does the UI show a grant as if it were a decision?
7. Can the client fake identity, tenant, target or authorization?
8. Is the data already filtered before rendering?
9. Can a component execute a business command directly?
10. Is the action idempotent and replay-protected?
11. Are mandatory disclosures present at the decision and authorization points?
12. Can a failed or revoked component be safely degraded?
13. Is the action traceable to an interaction event, business event and audit record?
14. Can the model change be reviewed, proven, approved and rolled back?
15. Does the interface still make sense if the enterprise is not in the assumed industry?

A negative answer is a design defect, not a visual polish item.
