# 19 · Full Development Stance

Status: normative. This document fixes the development posture of EOI. It does not describe a feature, a phase or a pilot. It states what the project refuses to become.

## 1. The position

EOI is developed in full, not as a slice.

A slice is a vertical cut that is made to look complete by removing the parts of the system that would contradict it. It typically has its own demo data, its own permissive path, its own local truth and a narrative that defers the hard invariants to a later stage. EOI cannot use that method. Its central claim is closure: the model, the compiler, the runtime, the execution protocol, the governance plane and the experience layer must agree at the same time. A cut that removes any one of them does not produce a smaller EOI. It produces a different system that merely uses EOI vocabulary.

The project therefore rejects three framings:

- **"MVP" as product scope.** There is no "minimum viable EOI" whose missing layers are allowed to be simulated.
- **Vertical slice as proof.** A single industry story, a single happy path or a single screen is not evidence that the kernel works.
- **Phase gate as permission to fake.** A later milestone is never an excuse for a present bypass.

Implementation order still exists. It is an engineering sequence, not a product boundary. Every increment must preserve the full loop it touches; it may be narrow in surface area, but it may not be shallow in semantics.

## 2. What "full" means

Full development means that every delivered capability is accountable to all of the following layers, even when only one layer is visibly changed:

| Layer | Non-negotiable obligation |
|---|---|
| Ontology | Every object, relation, state and event has one typed definition. No screen-local entity. |
| Model | The active compiled package is the source of structure, commands, rules, workspaces and projections. |
| Compiler | A model change is validated, proved where required, versioned and packaged before it can become active. |
| Runtime | Commands execute through deterministic handlers with preconditions, transitions and events. |
| EEP | Proposal, decision, authorization, execution and verification remain separate records. |
| Governance | Permission, risk, approval, delegation, grant and audit are enforced server-side. |
| Experience | Every visible field, action, status and visualization is a projection of the model and its runtime facts. |

No layer may be replaced by a frontend convention. No layer may be deferred behind a flag that silently widens authority. No layer may be represented by fabricated data in a production path.

## 3. Why a slice fails here

A conventional product can hide an incomplete kernel behind a polished workflow. EOI cannot, because its value is precisely the invariant that the workflow is supposed to prove:

1. **A slice hides cross-layer contradiction.** A screen can show "approved" while the grant is absent, or "verified" while the evidence is missing. The contradiction only appears when the layers are exercised together.
2. **A slice creates a second source of truth.** Demo objects, local decisions and browser-side statuses begin to behave like the model. Once that happens, the interface teaches a false system.
3. **A slice trains the organization to accept fake authority.** A button that appears to execute without a grant is not a prototype detail. It is a governance defect that survives into production habits.
4. **A slice makes the model optional.** If the page still works when the model is wrong, the model is decoration. EOI requires the page to fail, degrade or refuse when the model and authority do not support it.
5. **A slice cannot demonstrate evolution.** The distinctive EOI loop is observe → propose → decide → apply → verify. A cut that stops before proof-bound evolution demonstrates only a conventional CRUD application.

## 4. Development rules

These rules are binding for every change.

### 4.1 One semantic source

Every object shown in the web client comes from the compiled model or from a runtime record governed by that model. A page may not define its own entity, its own command or its own status vocabulary. Presentation labels may be translated; semantics may not be forked.

### 4.2 One authority path

Every action that changes enterprise state crosses the same boundary as the API and the runtime. The browser composes a request. It does not grant, execute or verify by itself. A local annotation is allowed only when it is explicitly labelled as an annotation and cannot be mistaken for a model change, a decision, a grant, an execution or a verification.

### 4.3 One full loop per increment

An increment may add one workspace, one visualization or one command family, but it must keep the complete loop intact for what it touches:

```
target → claim → evidence → option → decision → authorization → execution → verification → learning
```

If an increment cannot close that loop, it is a library or infrastructure change, not a product slice, and it must be described as such.

### 4.4 No production demo path

Illustrative data is permitted only in a clearly separated prototype or test fixture. It may not be reachable through the production workbench, and it may not share identifiers, endpoints or storage with a tenant's real records.

### 4.5 No silent degradation

When the server rejects an action, the client shows the rejection and preserves the draft. It does not retry with a broader grant, invent a success state or hide the failed boundary. When a model is unavailable, the client says so and refuses model-dependent actions.

### 4.6 Visualizations are derived, not decorative

A graph, matrix, timeline, diff or bullet chart must be computed from loaded model or runtime data. It must expose its source, its empty state and its uncertainty. A visualization that cannot be traced to a record is an illustration, not an instrument.

### 4.7 The web client is core

The web client is not a marketing layer attached to the kernel. It is the place where the enterprise model becomes inspectable and actionable. It is therefore part of the model's contract: a change to the model, a command, a grant or a verification is incomplete until the corresponding projection and interaction are coherent.

## 5. What counts as done

A capability is done for full development only when all of the following are true:

- its objects and relations exist in the active compiled package;
- its commands have preconditions, permissions, risk and transition semantics;
- its reads and writes pass through the API with tenant and role enforcement;
- its decisions, grants, executions and verifications are separately recorded;
- its UI states are derived from those records and remain correct after reload;
- its visualizations have a source path, an empty state and a failure state;
- its documentation states the boundary it obeys and the evidence it produces;
- its tests cover the refusal cases, not only the happy path.

A capability that only works with seeded data, a special token or a hidden bypass is not done. A capability that works only in one lens but leaves the shared case spine inconsistent is not done.

## 6. Relation to the interaction layer

Documents 16–18 define the interaction philosophy, architecture and boundaries. This document fixes their development posture:

- the six interaction spaces are lenses over one case, not six separate products;
- the nine interaction primitives are verbs over model-backed targets, not navigation labels;
- the presentation contract is not a permission to invent data;
- the action contract is not an execution;
- the absence of authority is a first-class interface state.

The web workbench at `/workspace/` is the current expression of that posture. Its contract is [20 · Web Workbench Contract](20-web-workbench.md). The standalone prototype under `prototype/web/` remains a visual reference and a design argument; it is not the production path and it is not evidence that the full loop has been implemented.

## 7. Review checklist

Before any change is accepted, answer these questions:

1. Which compiled model element does this object or action come from?
2. Which server-side record proves the state shown on screen?
3. What happens when the model is absent, stale or unauthorized?
4. Can the same result be produced by reloading the page and reading the API again?
5. Does the change preserve the separation of decision, authorization, execution and verification?
6. Does any new visualization have a traceable source and an honest empty state?
7. Is any demo or fixture data able to enter a tenant path?
8. Does the documentation describe the boundary rather than only the feature?

A "no" to any question blocks the change. A "we will do it in the next phase" is not an answer; it is the slice reflex this document exists to reject.

## 8. Summary

EOI is built as a whole system with an explicit implementation order. The order is allowed to be incremental. The semantics are not. Every increment must remain accountable to the model, the compiler, the runtime, the execution protocol, the governance plane and the experience layer. That is the meaning of full development here.
