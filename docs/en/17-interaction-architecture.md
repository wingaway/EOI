# 17 · Interaction Architecture and the EOI Interaction Language

> Status: Normative architecture and standards document.
>
> This document turns the philosophy in [16 · Interaction Philosophy](16-interaction-philosophy.md) into an implementable interaction layer. It does not redefine the enterprise model, the compiler, EEP or the security control plane. It defines how human intent, enterprise semantics, presentation and governed action are connected.
>
> Normative keywords follow RFC 2119: **MUST**, **MUST NOT**, **SHOULD**, **SHOULD NOT**, **MAY**.

## 1. Scope and position

The interaction layer is an independent architecture layer between the enterprise model and the human.

| Layer | Question it answers | It does not answer |
|---|---|---|
| Enterprise model | What exists, what can happen, how is the enterprise organized? | How a person understands or authorizes it |
| Interaction architecture | How does a person understand, express, shape, decide, authorize and evaluate? | What the enterprise's objects and rules are |
| Runtime and EEP | How does an authorized action execute and produce evidence? | Why the action should exist |
| Governance | Who may decide, authorize, execute and be accountable? | How to render a workspace |

The interaction layer MAY request a business action. It MUST NOT execute that action itself. It MAY display an inference. It MUST NOT promote the inference to a confirmed enterprise fact. It MAY present an authorization entry point. It MUST NOT create authority.

### 1.1 Implementation status

This document is the target architecture for EOI-IL. The current `/workspace/` is a first-party, model-grounded renderer. It reads model, entity, workspace, grant, session and proposal APIs directly; it does not persist `interaction_*` records and does not expose `/intents`, `/contexts`, `/targets`, `/presentations`, `/actions`, `/sessions`, `/participations`, `/events`, `/proactive` or `/feedback`.

The workbench therefore MUST NOT claim EOI-IL conformance. The boundary is declared in [20 · Web Workbench Contract](20-web-workbench.md). Implementing the persistence and endpoints in this document is a tracked backlog item, not an implied capability of the direct renderer.

## 2. Core object model

Seven objects form the semantic core. They are logical concepts, not necessarily seven services.

| Object | Purpose | Central question |
|---|---|---|
| **Interaction Intent** | Structured interpretation of what the human wants | What is the human trying to do? |
| **Interaction Target** | Reference to the enterprise object, concept, relation, state, event, objective, plan or evidence | What is being interacted with? |
| **Interaction Context** | Enterprise, temporal, operational and governance situation | In what situation? |
| **Interaction Specification** | Primitive, operation, target, context, constraints and permissions | How should this interaction be organized? |
| **Presentation Contract** | What must be shown, in what structure and with what evidence | What should the human see? |
| **Action Contract** | What the human may request, under which contract and with which governance | What may the human do? |
| **Interaction Session** | Continuity, state, history and traceability of the interaction | How does this interaction persist and remain accountable? |

The relationship is not a one-way pipeline. A presentation can produce a new intent. An action can change the target. An evaluation can reopen the definition. The **Interaction Session** is the continuity container, not a single request record.

## 3. Interaction language

### 3.1 Primitives

The nine primitives in [16 · Interaction Philosophy](16-interaction-philosophy.md) are the only interaction categories. An implementation MUST NOT invent a new top-level primitive for an industry use case. Industry-specific meaning belongs in the target, model and operation.

### 3.2 Operations

A primitive is a semantic category; an operation is a typed action within it. Operations MUST be registered with an input and output contract. An LLM MUST NOT create an unregistered operation at runtime.

| Primitive | Operations (non-exhaustive) |
|---|---|
| Understand | Explain, Inspect, Compare, Investigate |
| Express | Describe, Attach, Clarify, Feedback |
| Define | Create, Update, Deprecate, Validate |
| Relate | Link, Trace, Compare, Impact |
| Compose | Plan, Allocate, Sequence, Combine |
| Control | Authorize, Restrict, Revoke, Suspend |
| Act | Start, Submit, Invoke, Delegate, Cancel |
| Evaluate | Measure, Verify, Assess, Diagnose |
| Evolve | Propose, Migrate, Release, Rollback |

### 3.3 Intent record

An intent record MUST preserve ambiguity rather than hiding it.

```json
{
  "intent_id": "intent_001",
  "primitive": "understand",
  "operation": "investigate",
  "target_ref": "target_customer_churn",
  "parameters": {
    "time_range": {
      "start": "2026-09-01",
      "end": "2026-11-30"
    }
  },
  "recognition": {
    "recognized": true,
    "confidence": 0.82,
    "ambiguities": ["population_scope"],
    "assumptions": ["active customers exclude prospects"],
    "missing_context": ["region"],
    "resolution_strategy": "present_then_clarify"
  }
}
```

The confidence value is diagnostic, not authorization. A high-confidence interpretation of “pay this invoice” MUST NOT be treated as a decision or a grant.

## 4. Target reference

A target reference is the join between interaction semantics and the enterprise model.

```json
{
  "target_id": "target_001",
  "target_type": "entity",
  "model_ref": {
    "model_id": "service_contract",
    "model_version": "1.4.0"
  },
  "instance_ref": {
    "entity_type": "ServiceContract",
    "entity_id": "SC-2026-0042"
  },
  "tenant_id": "tenant_001"
}
```

The eight target types are Entity, Concept, Relation, State, Event, Objective, Plan and Evidence. A target MUST resolve to a real model element or a registered query/evidence reference. A target MUST NOT be created solely because a user mentioned a phrase.

Targets support four cardinalities:

| Cardinality | Meaning | Execution rule |
|---|---|---|
| `single` | One object | Revalidate identity and state |
| `collection` | An explicit set | Revalidate every member |
| `query` | A condition-defined set | Re-run the registered query before action |
| `composite` | Multiple typed objects | Validate every part and its relation |

A dynamic target MUST retain its query definition, evaluation time and scope. A UI MUST NOT submit a stale collection as if it were a current transaction target.

## 5. Context

Context is not chat history. It is the current enterprise and governance situation.

| Dimension | Content |
|---|---|
| **Actor** | Authenticated identity |
| **Participation** | Current participation mode |
| **Intent** | Current structured intent |
| **Target** | Current target references |
| **Enterprise** | Tenant, model package and version |
| **Temporal** | Time zone, business date and `as_of` |
| **Operational** | Objective, activity, execution and related state |
| **Governance** | Policy version, risk level and authority scope |
| **Knowledge** | Data, documents, model elements and evidence |
| **History** | Prior interaction relevant to this goal |

Context MAY be inherited across steps of one interaction. Permission MUST NOT be inherited merely because context was inherited. A model version, policy version or data time point used in a decision MUST be recorded in the context snapshot.

## 6. Presentation Contract

A Presentation Contract is the deterministic interface between intent understanding and rendering.

```json
{
  "presentation_id": "pres_001",
  "presentation_type": "analysis",
  "pattern": "performance_analysis",
  "target_refs": ["target_001"],
  "layout": {
    "primary": "summary",
    "secondary": ["chart", "table", "evidence"]
  },
  "sections": [
    {"type": "summary", "source_ref": "analysis_001"},
    {"type": "chart", "source_ref": "chart_001"},
    {"type": "evidence", "source_ref": "evidence_001"}
  ],
  "interaction": {
    "allow_expand": true,
    "allow_drill_down": true,
    "allow_feedback": true
  },
  "governance": {
    "required_disclosures": ["provenance", "confidence", "authorization_state"]
  }
}
```

### 6.1 Presentation vocabulary

The platform vocabulary MUST be industry-neutral:

`Conversation`, `Text`, `Form`, `Table`, `Chart`, `Graph`, `Timeline`, `Map`, `Workspace`, `Simulation`, `Evidence Viewer`.

A presentation form is selected by information shape and cognitive task, not by industry. A timeline is used for temporal order; a graph for dependency; a table for comparison; an evidence viewer for provenance.

### 6.2 Patterns

Patterns are reusable compositions, not pages:

`Entity Overview`, `Collection Browse`, `Performance Analysis`, `Comparison`, `Relationship Exploration`, `Timeline Inspection`, `Structured Editing`, `Decision Workspace`, `Approval Workspace`, `Execution Workspace`, `Model Design`, `Simulation`.

A pattern MUST declare its required data shapes, minimum components and governance disclosures.

### 6.3 Progressive disclosure

A presentation MAY provide Essential, Contextual and Full Detail levels. It MUST NOT allow a concise view to hide mandatory risk, authorization scope, provenance, material assumptions or decision evidence. High-risk actions MUST present the required disclosures before authorization, regardless of user preference.

## 7. Action Contract

An Action Contract describes what the interface may request. It is not an authorization decision, an execution grant or a business result.

```json
{
  "action_id": "action_confirm_order",
  "action_type": "business_command",
  "label": "Confirm order",
  "target_ref": "target_001",
  "command": {
    "command_id": "ConfirmSalesOrder",
    "command_version": "1.0"
  },
  "input_schema_ref": "schema.confirm_order.v1",
  "risk_class": "R3",
  "authorization": {
    "required": true,
    "grant_ref": null
  },
  "execution": {
    "protocol": "EEP",
    "idempotency_required": true
  },
  "result_contract": {
    "success_event": "SalesOrderConfirmed",
    "evidence_required": true
  }
}
```

Action types MUST include at least: `Navigation`, `Query`, `Interaction`, `Model Change`, `Business Command`, `Execution Request` and `Governance Action`. They MUST NOT share an undifferentiated execution path.

### 7.1 Action lifecycle

```
Draft → Proposed → Decided → Authorization Pending
→ Authorized → Executing → Result Pending Verification
→ Verified / Failed / Rejected / Cancelled
```

`Draft` and `Decided` are interaction states, not persisted EEP session statuses. The server session uses the [04](04-execution-protocol-eep.md) machine (`requested`, `authorized`, `running`, `waiting`, `suspended`, `succeeded`, `failed`, `cancelled`, `rejected`). `Result Pending Verification` is the `succeeded` session whose `verification_status` is still `unverified`; only an independent verifier can move it to `Verified` with `business_result=met` or to a recorded `not_met`. The client MUST NOT collapse these states.

Read-only queries may take a shorter path. Model changes, payments and material transactions MUST traverse validation, authorization and verification appropriate to their risk.

### 7.2 Server authority

The frontend MAY display an authorization state. The server MUST revalidate identity, target existence, current state, model version, data scope, grant validity, revocation, idempotency and separation-of-duties rules at execution time. A client-side `authorized: true` field has no authority.

## 8. Interaction Session

A session is a continuous interaction around a human intent, enterprise goal or problem.

```json
{
  "session_id": "is_001",
  "status": "active",
  "actor_id": "user_001",
  "primary_intent_ref": "intent_001",
  "primary_target_refs": ["target_001"],
  "context_ref": "ctx_001",
  "model_package_version": "1.4.0",
  "active_presentation_id": "pres_001",
  "active_actions": [],
  "created_at": "2026-12-01T10:00:00+08:00"
}
```

Session states: `Created`, `Active`, `Waiting`, `Suspended`, `Completed`, `Archived`.

A session MUST preserve intent history, target history, context snapshots, presentation history, action history, decision history, authorization references and evidence references. Chat text is a message, not an enterprise event. Business facts, execution facts, audit facts and interaction facts MUST remain separate event classes.

## 9. Adaptive Interaction Renderer

AIR converts a validated interaction specification into a render tree. It is a deterministic compiler, not an LLM that writes production HTML.

```
Intent & Context
→ Data Requirement Resolution
→ Presentation Planning
→ Specification Validation
→ Component Resolution
→ Governance Validation
→ Layout Compilation
→ Render Tree
→ Client Rendering
```

The renderer MUST:

1. accept only registered component types;
2. validate data against declared schemas;
3. expose only declared interactions;
4. consume only authorized data projections;
5. enforce mandatory disclosures;
6. fall back to a known-safe presentation when planning fails;
7. record the specification, component versions and data references used.

AI MAY propose a pattern, structure and component composition. It MUST NOT bypass validation, execute business commands or invent unregistered capabilities.

## 10. EICS component standard

### 10.1 Definition

An EOI Interaction Component is a reusable interaction unit with explicit semantics, data contract, presentation capability, interaction capability and governance constraints.

Component IDs use a namespace:

```
<namespace>.<category>.<component_name>
```

Examples: `eoi.semantic.entity_header`, `eoi.data.data_table`, `acme.enterprise.machine_status`.

### 10.2 Definition fields

A component definition MUST include:

- identity: `component_id`, `version`;
- classification: `category`, `semantic_role`;
- description: `name`, `description`, `purpose`;
- data contract: `input_schema_ref`, `output_schema_ref`;
- presentation contract: modes and responsive modes;
- interaction contract: supported events and interactions;
- composition: slots and children policy;
- governance: permissions, security profile, `direct_execution`;
- accessibility profile;
- renderer compatibility;
- lifecycle status.

`direct_execution` MUST default to `false`. A component MUST NOT hold business execution authority.

### 10.3 Categories and semantic roles

Category describes the technical family; semantic role describes the interaction meaning.

| Example | Category | Semantic role |
|---|---|---|
| Data Table | data | collection_view |
| Entity Header | semantic | entity_identity |
| Metric Group | semantic | quantitative_summary |
| Approval Panel | governance | authorization_review |
| Timeline | data | temporal_history |
| Model Editor | workspace | model_definition |
| Action Bar | interaction | action_entry |

### 10.4 Manifest

A Component Manifest describes a distributable package: package identity, version, publisher, components, dependencies, compatibility, permissions, security, artifacts, signature and license.

A manifest MUST be signed before production release. Artifact digests MUST be computed by the build pipeline, not supplied by the publisher. A registry MUST verify dependencies, version ranges, schema compatibility, renderer compatibility, signature and revocation.

### 10.5 Registry lifecycle

```
Submitted → Parsed → Validated → Tested → Approved → Released
→ Deprecated → Revoked → Retired
```

A revoked component MUST be blocked from new installation. Existing sessions MAY use a compatible version only under an explicit migration or safe-degradation policy. Revoking a component MUST NOT roll back business transactions it previously produced.

## 11. EPDL presentation description language

EPDL is a declarative JSON language. It MUST NOT contain arbitrary JavaScript, SQL, expressions, API URLs or permission logic.

Top-level fields:

| Field | Required | Purpose |
|---|---|---|
| `spec_id` | yes | Unique specification identity |
| `dsl_version` | yes | Language version |
| `intent` | yes | Primitive and operation |
| `target` | yes | Target reference |
| `data_contract` | yes | Authorized data references and schemas |
| `layout` | yes | Component tree |
| `interaction` | yes | Registered actions and navigation |
| `governance` | yes | Policy, disclosures and risk presentation |
| `metadata` | no | Generation, confidence and provenance |

```json
{
  "spec_id": "presentation.service_contract.overview",
  "dsl_version": "1.0",
  "intent": {"primitive": "understand", "operation": "inspect"},
  "target": {
    "type": "entity",
    "ref": {
      "model_id": "service_contract",
      "model_version": "1.4.0",
      "instance_id": "SC-2026-0042"
    }
  },
  "data_contract": {
    "datasets": [
      {
        "data_id": "contract",
        "schema_ref": "service_contract.summary.v1",
        "source_ref": "query.service_contract.summary",
        "access_mode": "read"
      }
    ]
  },
  "layout": {
    "node_id": "root",
    "node_type": "component",
    "component_ref": {
      "component_id": "eoi.workspace.standard",
      "version": "1.0.0"
    },
    "slots": {
      "content": [
        {
          "node_id": "header",
          "node_type": "component",
          "component_ref": {
            "component_id": "eoi.semantic.entity_header",
            "version": "1.0.0"
          },
          "data_ref": "contract"
        }
      ]
    }
  },
  "interaction": {
    "available_actions": [
      {"action_ref": "action.view_contract", "presentation_mode": "visible"},
      {"action_ref": "action.request_change", "presentation_mode": "visible"}
    ]
  },
  "governance": {
    "data_policy_ref": "policy.service_contract.presentation",
    "action_policy_ref": "policy.service_contract.actions",
    "required_disclosures": ["provenance", "authorization_state"]
  }
}
```

Validation MUST cover syntax, schema, semantics, references, component compatibility, governance, layout and accessibility. A failed specification MUST NOT enter production rendering.

## 12. ICEP component event protocol

Components emit interaction events. They do not emit business facts.

Event categories: `Navigation`, `Selection`, `Input`, `Presentation`, `Action`.

```json
{
  "event_id": "ice_001",
  "event_type": "action.invoke",
  "event_version": "1.0",
  "tenant_id": "tenant_001",
  "session_id": "is_001",
  "presentation_id": "pres_001",
  "component": {
    "component_id": "eoi.interaction.action_bar",
    "component_version": "1.0.0",
    "instance_id": "component_instance_001"
  },
  "actor": {"identity_id": "user_001"},
  "target_refs": ["service_contract:SC-2026-0042"],
  "action_ref": "action.request_change",
  "payload": {},
  "correlation_id": "corr_001",
  "occurred_at": "2026-12-01T10:05:00+08:00"
}
```

The server MUST verify the event's actor, tenant, target and action reference against the authenticated session and the stored specification. Client-supplied identity, tenant, target and authorization fields are claims, not evidence.

Actions with side effects MUST use a server-issued action ID, idempotency key, expiry and replay protection. The browser's component or event ID is not a credential.

## 13. Renderer compatibility

A renderer declares a capability profile:

```json
{
  "renderer_id": "eoi.web_renderer",
  "renderer_version": "1.0.0",
  "renderer_api_version": "1.0",
  "supported_dsl_versions": ["1.0"],
  "supported_component_categories": [
    "foundation", "semantic", "data",
    "interaction", "governance", "workspace"
  ],
  "supported_features": [
    "responsive_layout", "keyboard_navigation",
    "screen_reader", "streaming_updates"
  ],
  "supported_modes": ["desktop", "tablet", "mobile"]
}
```

Semantic compatibility and visual compatibility are separate. A web table and a mobile record list may differ visually but MUST preserve field meaning, data authority, action contract and governance disclosures.

The following MUST NOT be removed by responsive degradation: transaction object and amount, risk warnings, authorization scope, decision evidence, execution state and material side effects.

## 14. Interaction API and persistence

The interaction API is grouped by responsibility, not a single `/chat` endpoint.

| API group | Responsibility |
|---|---|
| `/intents` | Recognize, clarify, confirm and update intent |
| `/contexts` | Resolve, create, update and snapshot context |
| `/targets` | Resolve and query enterprise references |
| `/presentations` | Plan, validate, compile and retrieve |
| `/actions` | Validate, submit and track governed action requests |
| `/sessions` | Create, resume, suspend and close interaction sessions |
| `/participations` | Resolve participation and scope |
| `/events` | Subscribe to and query interaction events |
| `/proactive` | Manage signals, relevance and engagement |
| `/feedback` | Record evaluation and correction |

Interaction state MUST be stored outside business object tables. Core tables include `interaction_session`, `interaction_message`, `interaction_intent`, `interaction_target_ref`, `interaction_context`, `interaction_context_snapshot`, `interaction_participation`, `interaction_specification`, `interaction_presentation`, `interaction_action`, `interaction_event`, `interaction_feedback` and `interaction_proactive_signal`.

Every table MUST enforce tenant isolation. `interaction_target_ref` stores references, not copies of business objects. `interaction_message` is not `interaction_event`. `interaction_action` links to EEP session, grant and business object by stable IDs.

## 15. Conformance

An implementation conforms to this standard only when it passes all of the following.

| Test | What it proves |
|---|---|
| **Cross-enterprise reuse** | The same semantic component operates across models without industry forks |
| **Semantic correctness** | Currency, percentage, status and reference types retain meaning |
| **Action integrity** | A component can only invoke registered Action Contracts |
| **Cross-device consistency** | Layout may change; meaning, data scope and action boundaries do not |
| **Version compatibility** | Old specifications render or fail explicitly, never silently misrender |
| **Epistemic disclosure** | Fact, observation, inference, import and standard remain distinguishable |
| **Authority separation** | Proposal, decision, authorization, execution and verification are separate |
| **Data isolation** | Unauthorized fields never reach the client projection |
| **Safe fallback** | Invalid AI planning falls back to a verified presentation, never arbitrary code |
| **Audit traceability** | Specifications, component versions, data references and actions are recoverable |

## 16. Build order

The build order is a dependency order, not a reduced product scope.

1. **Semantic foundation** — primitive registry, target reference, context, session, specification and event schemas.
2. **Deterministic renderer** — EPDL parser, validators, component registry, render tree builder and safe fallback.
3. **Governed action** — Action Contract, action gateway, server revalidation, idempotency and audit binding.
4. **Model and data adapters** — model metadata, authorized data projection, provenance and freshness.
5. **Adaptive planning** — intent resolution, pattern selection and specification generation.
6. **Extension ecosystem** — manifest, signing, dependency resolution, certification and revocation.
7. **Proactive interaction** — signal evaluation, relevance policy and pre-authorized action envelopes.

Each stage MUST preserve the boundaries in [18 · Interaction Boundaries](18-interaction-boundaries.md). No later stage may weaken an earlier stage's authority or epistemic guarantees.

## 17. Relationship to formal closure

Interaction is not outside EOI's formal discipline. A production interaction surface MUST be traceable to:

- a compiled and released model package;
- a valid Interaction Specification and Presentation Contract;
- a registered component version;
- an authorized data projection;
- a registered Action Contract;
- a grant, approval and execution session where action occurs;
- an interaction event and, where material, an audit record.

A presentation is not a proof of business truth. An action is not a proof of outcome. The interaction layer must make the chain from claim to evidence and from request to verified result inspectable.

## 18. Full development stance

The interaction layer is developed in full, not as a vertical slice or a staged demo. This is a normative constraint on the build order above: an increment may be narrow in surface area, but it must preserve the semantic source, authority path, case spine and verification chain it touches. Demo data may not enter a tenant path; a presentation contract may not invent facts; an action may not bypass EEP. The formal position, rules and definition of done are in [19 · Full Development Stance](19-full-development-stance.md).
