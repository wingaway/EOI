# 20 · Web Workbench Contract

Status: normative. This document defines the maintained web workbench at `/workspace/` as a core part of EOI, not as a presentation layer added after the kernel.

## 1. Position

The workbench is the place where the enterprise model becomes inspectable and actionable. It is therefore part of the model contract:

- the active compiled package decides which entities, commands, workspaces, rules, capability bindings and role projections exist;
- the API decides what may be read in a tenant and role context;
- EEP decides whether an action may be authorized, executed and verified;
- the workbench composes requests and renders state. It does not hold execution authority and does not create a second source of truth.

A change to the model, a command, a grant or a verification is incomplete until the corresponding projection and interaction are coherent. This is the frontend consequence of [19 · Full Development Stance](19-full-development-stance.md).

### 1.1 Interaction boundary

The workbench is a **first-party direct renderer**, not an EOI-IL client. It calls the governed HTTP APIs and renders their records. It does not create or persist the interaction objects defined in [17 · Interaction Architecture](17-interaction-architecture.md), and it does not expose `/intents`, `/contexts`, `/targets`, `/presentations`, `/actions`, `/sessions`, `/participations`, `/events`, `/proactive` or `/feedback`.

This document therefore does not claim EOI-IL conformance. The direct renderer is the honest current boundary; [17](17-interaction-architecture.md) is the target architecture and its persistence layer remains backlog. A future EOI-IL client would be an additional consumer of the same server authority, not a replacement for it.

## 2. Runtime topology

The workbench is a Go package, `eoi/web`, embedded with `//go:embed` into the `eoi-core` binary and served at `/workspace/`. The existing Operator Console remains at `/ui/`; `/` redirects to `/workspace/`.

The handler:

- strips the `/workspace` prefix before serving embedded assets;
- sets `Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; font-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'`;
- sets `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: same-origin` and a restrictive `Permissions-Policy`;
- serves `index.html` with `no-store`, and versionless static assets with a short cache.

`index.html` contains no inline script and no inline style. The client is native ES modules; there is no Node build step in the binary path. This is a deployment choice, not a reduction of the interaction contract.

## 3. Route contract

| Route | Responsibility |
|---|---|
| `#/overview` | Workspace overview: active cases, signals, model state, capability gaps, epistemic ledger |
| `#/case/{entityType}/{entityId}/{lens}?ws={workspaceId}` | One case in one of six lenses |
| `#/atlas` | Model atlas: entities, commands, workspaces, rules, releases, diff, capabilities |
| `#/governance` | Governance ledger: EEP sessions, approvals, delegations, audit chain |

Rules:

- A route is a location, not an authorization. Every route still loads through the API and respects tenant and role boundaries.
- A case route is stable under lens changes. Changing `{lens}` must not destroy the case's claims, evidence, decisions, authorization requests, draft or notes.
- A workspace query is a projection hint. The server remains the authority for which fields and actions the role may see.
- Unknown targets render an explicit empty or error state. They do not fall back to a demo object.

## 4. Case spine

A **Case** is the interaction container. It is not a new kernel entity. It carries:

```text
target refs
  + claims (epistemic status, source, as-of)
  + evidence (source record, chain, freshness)
  + relations (model and runtime edges)
  + options / draft
  + constraints / authority
  + decisions (case-local unless a server record exists)
  + authorization requests / grants
  + execution sessions
  + notes (explicitly local)
```

The case spine is shared by all six lenses. A lens may emphasize a subset; it may not fork the case.

### 4.1 Claim status

A claim is rendered with one of the epistemic statuses defined in [18 · Interaction Boundaries](18-interaction-boundaries.md):

`Explicit` · `Observed` · `Inferred` · `Imported` · `Standard` · `Contested` · `Confirmed` · `Rejected`.

The workbench derives claims from the entity record, the role-projected workspace values, and the sessions bound to this entity. A challenge or confirmation is a case annotation; it does not rewrite the source record. The source path and as-of time remain visible.

### 4.2 Decision, authorization, execution, verification

These are separate states and separate records:

| State | Workbench behavior |
|---|---|
| Decision | Writes a case-local decision. A local decision is not a server approval. |
| Authorization request | Creates a local request; when the actor has `grant.issue`, the modal can call `POST /grants`. |
| Execution | Requires a grant id and calls `POST /execute`; server rejection is displayed, never converted to success. |
| Verification | Read from the EEP session's verification status and business result; the client does not infer it. |

A local note is stored under `eoi.workbench.case.{tenant}.{type}.{id}` and is labelled as a case note. It cannot become a model change, grant, execution or verification.

## 5. Lens contract

| Lens | Question | Primary derived material |
|---|---|---|
| Understand | What is true, what is happening, and why? | Relations, claims, evidence, entity state |
| Define | What does this mean, and what are the rules? | Compiled entity definition, attributes, commands, rules, role × command authority |
| Organize | How does purpose become coordinated activity? | Goals, tasks, capability coverage, activity timeline |
| Execute | What is actually being done, and what is blocking it? | Authority rail, available commands, EEP sessions, grant list and revocation |
| Evaluate | What outcome, cost and risk resulted? | Outcome bullet, guardrails, attribution, sessions, evidence |
| Evolve | How should the model or operating way change? | Entity model version binding, release state, proposal link to Atlas |

Each lens must:

1. read from the shared case, not from a private fixture;
2. state the authority boundary it does not cross;
3. have a meaningful empty state that does not pretend to have data;
4. preserve the case when the user changes lens;
5. expose a path from a visible claim to its evidence.

## 6. Visualization contract

Every visualization is derived from loaded model or runtime data. An illustration that cannot be traced is not an instrument.

| Visualization | Source | Empty / failure state |
|---|---|---|
| Relationship graph | Case relations, entity, commands, tasks, sessions, goals, capabilities, evidence | "No relations" with source hint |
| Model composition | Active package entities, commands, rules and workspaces | "No active model" state |
| Claim composition | Case claims and their epistemic status | "No claims" state; unknown statuses are not promoted |
| Command risk profile | Declared `risk` on loaded commands; state availability where projected | "No commands" state; risk is declared, not evaluated |
| Case event timeline | Dated sessions, decisions and evidence in the case | "No dated events" state |
| Session outcomes | EEP execution sessions and their status | "No sessions" state |

Execution status and business verification MUST use different visual semantics. Blue marks an execution session (`requested`, `authorized`, `running`, `succeeded`); green marks a model-grounded or verified state (`verified`, `met`, `completed`). A `succeeded` session with `verification_status=unverified` is blue and carries the text "unverified"; it MUST NOT be rendered green.
| Capability matrix | `/capabilities/map` scores and gaps | Empty map state; gap count stays honest |
| Activity timeline | Operating activities and tasks | Empty activities; no synthetic bars |
| Metric bullet | Outcome actual / target / guardrails | "No outcome" state |
| Authority matrix | Role schema and command permissions | Explicit "not projected" state |
| Model diff | `/model-diff` changes | "No diff" state; never invents change rows |
| Evidence chain | Case evidence and source records | Empty chain; no placeholder evidence |

Charts are the default reading surface for distribution, sequence, composition and risk structure. The overview, Understand, Execute, Evaluate, Governance and Atlas views surface a chart whenever the question is quantitative or temporal; tables remain for inspection and audit. A table may not replace a chart when the user's question is "how much", "in what order" or "made of what".

The relationship graph supports drag, zoom, reset and click-to-inspect. Labels may be suppressed to avoid collisions; hovering or selecting a node reveals its label and id. Suppression is a legibility rule, not a data rule.

## 7. Action lifecycle

The workbench implements the following visible lifecycle:

```text
Draft → Proposed → Decided → Authorization Pending
→ Authorized → Executing → Result Pending Verification
→ Verified / Failed / Rejected / Cancelled
```

`Draft`, `Proposed` and `Decided` are workbench states. They are not persisted EEP session statuses. The server session follows [04](04-execution-protocol-eep.md): `requested`, `authorized`, `running`, `waiting`, `suspended`, `succeeded`, `failed`, `cancelled`, `rejected`. `Result Pending Verification` is a `succeeded` session with `verification_status=unverified`; it becomes `Verified` only when an independent verifier records `business_result=met` or `not_met`. `Verified` records that verification happened; it does not mean the business goal was met. The `business_result` field carries `met` or `not_met`.

- **Draft** is local and reversible. It is not written to the production model.
- **Proposed** is a request or a change proposal, not an approval.
- **Decided** is a recorded decision. It may still lack authorization.
- **Authorization Pending** is a visible wait for an approval or approver; it is not a grant.
- **Authorized** requires a server grant bound to this command and model version. The workbench displays the grant id.
- **Executing** requires `POST /execute`; the client displays the server's session id and status.
- **Result Pending Verification** means execution succeeded but the business result is unverified.
- **Verified / Failed** comes from EEP and evidence. The client does not promote a completed session to a verified business outcome by itself.

Buttons do not skip states. A refusal at any step leaves the draft intact and shows the refusal reason.

A command whose declared `from` states do not include the current entity state is rendered as **Blocked by state** and exposes no decision, authorization or execution button. The state is read from the entity record; it is not inferred from the page.

## 7.1 Command scope

The authority rail is scoped to the command it describes. A decision, grant or session for another command is not rendered as evidence for this one.

## 8. API contract

Reads:

```text
GET /auth/session
GET /auth/config
GET /v1/tenants/{tenant}/model
GET /v1/tenants/{tenant}/model-releases
GET /v1/tenants/{tenant}/model-releases/{version}
GET /v1/tenants/{tenant}/model-diff?base=&next=
GET /v1/tenants/{tenant}/entities?entity_type=
GET /v1/tenants/{tenant}/entities/{type}/{id}
GET /v1/tenants/{tenant}/workspaces/{workspace}
GET /v1/tenants/{tenant}/workspaces/{workspace}/schema
GET /v1/tenants/{tenant}/operating
GET /v1/tenants/{tenant}/operating/goals
GET /v1/tenants/{tenant}/operating/model-change-proposals
GET /v1/tenants/{tenant}/eep/sessions?entity_type=&entity_id=&limit=   governance.read | entity.read | execution.request
GET /v1/tenants/{tenant}/eep/sessions/{session}
GET /v1/tenants/{tenant}/grants?entity_type=&entity_id=&limit=        grant.issue | execution.request (actor/owner scoped without grant.issue)
GET /v1/tenants/{tenant}/capabilities/map
GET /v1/tenants/{tenant}/data/lineage
GET /v1/tenants/{tenant}/audit
GET /v1/tenants/{tenant}/approvals
GET /v1/tenants/{tenant}/delegations
GET /v1/tenants/{tenant}/experience/model-schema
GET /v1/tenants/{tenant}/experience/role-schemas/{entity}/{role}
```

Writes:

```text
POST /v1/tenants/{tenant}/entities                              entity.write
POST /v1/tenants/{tenant}/grants                                grant.issue
POST /v1/tenants/{tenant}/grants/{grant}/revoke                 grant.issue + issuer/authorizer/owner
POST /v1/tenants/{tenant}/execute                               execution.request
POST /v1/tenants/{tenant}/eep/sessions/{session}/transition     execution.request
POST /v1/tenants/{tenant}/eep/sessions/{session}/verify         execution.verify
POST /v1/tenants/{tenant}/approvals                             governance.manage
POST /v1/tenants/{tenant}/approvals/{approval}/decide           governance.manage
POST /v1/tenants/{tenant}/operating/model-change-proposals/{id}/decide   operating.manage
POST /v1/tenants/{tenant}/operating/model-change-proposals/{id}/apply    operating.manage; applies the approved patch only
```

The client sends `Authorization: Bearer` plus `X-Tenant-ID` in token mode, or uses the same-origin session cookie and `X-CSRF-Token` when configured. It never calls an internal endpoint that bypasses the OpenAPI surface.

## 9. Client state rules

1. **No production fixture.** The workbench has no bundled enterprise dataset. The local mock server used for Playwright lives outside the repository and is not a production path.
2. **No optimistic authority.** The UI may show a pending state, but it may not show "authorized", "executed" or "verified" before the corresponding server record exists.
3. **No silent retry.** A failed write is shown with its status and message. The client does not retry with broader scope.
4. **No hidden model.** If `/model` is unavailable, model-dependent actions are disabled and the reason is visible.
5. **No annotation laundering.** Local notes and case decisions carry a visible "case" or "local" marker and cannot be mistaken for model changes or grants.
6. **Reload equivalence.** Any state shown after an action must be reproducible by reloading the page and reading the API again, except explicitly labelled local notes.

## 10. Visual and interaction system

The workbench uses a warm paper surface, deep ink-green primary, amber for attention, rust for refusal and a serif display face with a sans-serif UI face. These are not decorative choices:

- green marks model-grounded state and primary action;
- amber marks inference, pending or attention;
- rust marks refusal, risk or failure;
- violet marks evidence and provenance;
- blue marks execution sessions.

The layout is a spine–canvas–inspector arrangement. The case spine is persistent; the lens canvas changes; the inspector is available on demand and is not required to understand the case. The responsive layout keeps the same semantic order and moves the six lenses into a scrollable bottom rail on narrow screens. Charts lead their sections; tables and lists support drill-down rather than carrying the primary reading burden.

Accessibility requirements: keyboard focus, visible focus rings, modal focus trap and restore, `aria-label` on icon-only controls, no color-only status (status text is always present), and a reduced-motion fallback for non-essential transitions.

## 11. Full-development acceptance

The workbench is accepted only when all of the following hold:

- every visible object maps to a compiled model element or a governed runtime record;
- every action maps to a registered command and the correct permission;
- decisions, grants, executions and verifications are separately visible and separately sourced;
- every lens reads the same case spine and survives a lens change;
- every visualization has a source, an empty state and a failure state;
- a reload reproduces all non-local state;
- the mobile layout has no document-level horizontal overflow;
- the CSP is strict and the page contains no inline script or style;
- `go test ./web ./cmd/eoi-core` passes;
- the Playwright interaction checks pass against a fixture server, and the fixture is not reachable from production.

## 12. Non-goals

- The workbench does not publish, activate or roll back a model release by itself.
- It does not grant, execute or verify an action by itself.
- It does not generate arbitrary production HTML, JavaScript or SQL from a model.
- It does not replace the Operator Console or the CLI.
- It does not treat a completed browser session as a verified business outcome.

## 13. Relationship to the prototype

[`prototype/web/`](../../prototype/web/) is a dependency-free visual argument. It demonstrates the interaction language with illustrative data and no API. It remains useful as a design reference, but it is not the maintained workbench and it is not evidence that the full loop is implemented. The maintained contract is this document and the code in [`web/`](../../web/).
