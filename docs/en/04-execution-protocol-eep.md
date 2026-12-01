# 04 · Execution Protocol (EEP)

**Chinese original:** [../zh/04-执行协议-EEP.md](../zh/04-执行协议-EEP.md)

EEP is the contract between *what the enterprise wants done* and *who or what actually does it*. It keeps authorization, execution and accountability separate even when the executor is an AI agent.

## 1. Five kinds of executor

| Executor | Examples | Characteristic |
|---|---|---|
| **Human** | Employee, manager, expert | Judgment, physical action, accountability |
| **AI Agent** | Sales agent, procurement agent | Understanding, reasoning, planning, delegated execution |
| **Business Software** | ERP, CRM, WMS | Deterministic transaction processing |
| **External Service** | Supplier, logistics, payment provider | External specialist capability |
| **Physical Device** | Scanner, printer, scale | Sensing and acting in the physical world |

All can register as a **Capability Provider**:

```
Capability Definition → Provider → Binding → Execution Task → Execution Result
```

EOI organizes **capabilities**, not agents. The same inventory-check capability may be provided by a WMS, an AI agent or a warehouse employee; the runtime chooses by task requirements, not by which agent happens to be online.

## 2. Eight protocol objects

| # | Object | Answers |
|---|---|---|
| 1 | **Provider Identity** | Who executes, for which enterprise, with what identity |
| 2 | **Capability Manifest** | What capability it offers, with which inputs and outputs |
| 3 | **Execution Request** | What task must be done, with which goal and constraints |
| 4 | **Execution Grant** | Who authorizes what, inside which boundary |
| 5 | **Execution Session** | Execution progress, state and interaction context |
| 6 | **Execution Result** | Output, status and evidence |
| 7 | **Execution Event** | What happened during execution |
| 8 | **Accountability Record** | Who requested, executed, authorized and owns the result |

These objects have stable semantics and versions. Enterprises may extend business fields but may not change the protocol’s base meaning.

## 3. Capability Manifest

A provider does not register only a name and an endpoint. It declares a capability contract:

```json
{
  "manifest_id": "manifest_inventory_check_001",
  "provider_id": "inventory_agent_001",
  "provider_type": "ai_agent",
  "capabilities": [{
    "capability_id": "inventory_analysis",
    "version": "1.0.0",
    "input_schema": {"product_id": "string", "warehouse_id": "string"},
    "output_schema": {"available_quantity": "number", "shortage_quantity": "number"},
    "execution": {"mode": ["autonomous", "collaborative"], "interaction": "asynchronous"},
    "constraints": {"max_execution_time": 60, "requires_authorization": true},
    "risk_level": "medium",
    "evidence_requirements": ["source_reference"]
  }]
}
```

At minimum a capability declares: capability ID, version, input schema, output schema, preconditions, constraints, quality metrics, execution semantics, risk level and evidence requirements.

`inventory_check` is not one capability. It may mean book-stock lookup, physical count, quality-state inspection, available-to-promise calculation, forecast or discrepancy detection. Each is a distinct capability.

**Declared capability is not certified capability.** A manifest is a self-declaration. EOI separately maintains observed performance: accuracy, success rate, latency, availability, cost, capacity, compliance and evidence quality. Security trust is evaluated by the security plane and is not mixed into capability score.

Providers may be composed: a fast agent that needs human review, an authoritative WMS that does not forecast, and a slow human who can physically count can all participate in one capability network.

## 4. Execution Request

The operational runtime does not send a paragraph of prose to an agent or a chat message to an employee. It creates a standard request:

```json
{
  "execution_id": "exec_001",
  "tenant_id": "enterprise_001",
  "activity_id": "inventory_replenishment_001",
  "task_id": "task_inventory_check_001",
  "capability_requirement": {"capability_id": "inventory_check", "version_constraint": "^1.0.0"},
  "objective": {"description": "Determine available inventory", "success_criteria": ["quantity_verified"]},
  "input": {"product_id": "product_001", "warehouse_id": "warehouse_001"},
  "constraints": {"deadline": "2026-11-25T12:00:00Z", "max_cost": 10, "risk_level": "medium"},
  "execution_preference": {"mode": "collaborative", "provider_selection": "runtime_optimized"},
  "governance_context": {"policy_id": "inventory_policy_001", "accountability_owner": "person_001"}
}
```

Four concepts must not be conflated: the **objective** (why), the **task** (what work), the **capability requirement** (what ability) and the **request** (this specific execution).

## 5. Execution Grant

A Grant is a bounded, time-limited, auditable authorization to execute. Five principles:

1. **Least authority** — only the capability, target, scope and duration required.
2. **Explicit subject and issuer** — who grants, who receives, on whose behalf.
3. **Non-transitive by default** — delegation requires an explicit chain with remaining limits.
4. **Execution-time recheck** — a valid Grant at issue time can still be denied if policy, risk or tenant state changes.
5. **Command and model binding** — a Grant names exactly one command and the active model version that command was resolved from; another command or model version cannot consume it.

Authorization, execution and accountability are separate roles. The authorizer may be a human or a policy service; the executor may be an agent; the accountable owner is always a named human (`human:<id>`).

## 6. Execution Session

A Session tracks an execution from request to terminal state. The persisted session status machine is:

```
requested → authorized → running → (waiting | suspended)
          → succeeded | failed | cancelled | rejected
```

`waiting` and `suspended` return to `running`. Terminal states do not revive; a retry is a new session or an explicitly resumed one, never a silent status edit.

`requested` is a request without a grant. `authorized` means a valid, command-bound Grant exists. `running` is execution in progress. `succeeded` means the technical call and declared task completed; it does **not** mean the business outcome was met. Business verification is a separate state on the same session: `verification_status` is `unverified` after `succeeded` until an independent verifier records `met` or `not_met` through `execution.verify`.

- Every transition is timestamped and attributed.
- Asynchronous execution is first-class; a Session may wait for a human, an external system or a device.
- A human is not an API: the session supports requests for judgment, evidence upload and approval without pretending the person is a synchronous function call.
- Sessions are idempotent by `execution_id`; retries resume or return the existing state.

## 7. Execution Result

A result has three layers:

| Layer | Meaning |
|---|---|
| **Technical status** | Did the call complete? |
| **Task result** | Did the requested task produce its declared output? |
| **Business outcome** | Did the business state change as intended, with evidence? |

**Result submission is not business effect.** A payment instruction may be accepted while settlement is pending; a device may report “printed” while the physical label is wrong. The business outcome must be verified separately and linked to evidence.

## 8. Execution Event

Events record what happened during execution: accepted, started, progress, waiting, resumed, failed, compensated, completed. They carry execution ID, session ID, tenant, actor, timestamp, correlation ID and causation ID.

## 9. Accountability Record

The accountability record links requester, authorizer, executor, accountable owner, capability, policy version, evidence and outcome. It is the basis for dispute handling: who asked, who approved, what boundary applied, what actually happened and who owns the consequence.

Delegation transfers execution authority, never ultimate accountability.

## 10. Adapter layer

Adapters connect EEP to ERP, CRM, WMS, payment, logistics, devices and agents.

- Do not reinvent transport protocols; adapt to what the external system already provides.
- Device execution has physical side effects; it requires device identity, command signing, idempotency and a safe failure mode.
- External systems do not lose authority merely because they are integrated. The system of record remains explicit.

## 11. Idempotency and tracing

Every execution carries `execution_id`; every business command carries `command_id`; related work shares `correlation_id`; each event records `causation_id`; aggregate updates carry `aggregate_version` for optimistic concurrency.

## 12. Security boundaries

- Identity is not permission.
- Capability is not authorization.
- A successful call is not a valid business outcome.
- An agent may request, but only a Grant authorizes.
- A Grant may be rechecked and revoked at execution time.

## 13. API and delivery baseline

The delivery baseline exposes capability manifests, execution requests, grants, sessions, results and accountability records over HTTP, with PostgreSQL persistence, tenant isolation and audit. UI actions issue a single-use Grant before invoking the command.

## 14. Relationship to EOI modules

EEP is the execution spine used by the operating runtime, capability network, agent runtime, tool gateway and device runtime. It is not an optional integration layer.

## 15. Position of agents

### 15.1 Tool calls also use EEP

When an agent calls a tool, the call is an Execution Request with a capability requirement, constraints and a Grant. The tool gateway enforces the allow-list and records evidence.

### 15.2 Agents may delegate, but responsibility does not move

An agent may delegate a sub-task to another agent or a human, but the delegation chain remains explicit and the ultimate accountable owner does not change.
