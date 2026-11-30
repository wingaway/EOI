# 07 · Runtime and Device Platform

**Chinese original:** [../zh/07-运行时与设备平台.md](../zh/07-运行时与设备平台.md)

EOI separates three execution environments because they have different consistency, safety and failure requirements. Business logic must never connect directly to physical devices.

## 1. Three execution environments

| Environment | Runs | Constraint |
|---|---|---|
| **Business Runtime** | Transactions, commands, workflows, projections | Strong consistency, ACID, audit |
| **AI Runtime** | Understanding, planning, generation, agent loops | Probabilistic, sandboxed, proposal-oriented |
| **Device Runtime** | Local agent, peripherals, offline execution | Physical side effects, latency, disconnection |

### 1.1 Why separate them

A database transaction cannot wait for a printer. An LLM cannot be trusted to post inventory. A device may be offline when the cloud is available. Separation lets each environment use the right consistency model and fail independently.

### 1.2 Business must not connect directly to devices

All device access goes through the device runtime, capability manifest, Grant and command envelope. This prevents a business service from acquiring a hidden physical side effect that is neither authorized nor audited.

## 2. Four capability classes and routing

| Class | Example | Route |
|---|---|---|
| Read-only query | Stock lookup | Nearest authoritative provider |
| Deterministic write | Payment posting | Transactional handler |
| AI-assisted judgment | Risk classification | Agent with evidence and human escalation |
| Physical action | Label printing | Device runtime with signed command |

## 3. Dual-mode orchestration

- **Flow mode** — known, repeatable sequence with deterministic steps.
- **Goal mode** — outcome specified, plan generated and replanned as facts change.

Both produce the same Execution Request and Grant objects, so governance and audit do not depend on the orchestration mode.

## 4. Device and peripheral runtime

### 4.1 Two-level structure

- **Central Device Registry** — device identity, capabilities, tenant, location, firmware, trust state.
- **On-site Local Agent** — discovers peripherals, executes commands, buffers offline work, reports evidence.

### 4.2 Seven responsibilities of the local agent

1. Register and attest the device.
2. Discover and describe peripherals.
3. Accept only signed, authorized commands.
4. Enforce local time windows and Grants.
5. Execute idempotently and report results.
6. Buffer and replay offline work safely.
7. Report health, errors and evidence.

## 5. Device integration matrix

| Device type | Integration | Example |
|---|---|---|
| Networked device | Vendor API / protocol adapter | Printer, scale, camera |
| Local peripheral | OS driver / local agent | Scanner, cash drawer |
| PLC / industrial | Gateway / OPC-UA / Modbus | Production line |
| Mobile | App / SDK | Warehouse handheld |

### 5.1 Unified command envelope

Every device command carries command ID, device ID, tenant, capability, parameters, deadline, Grant reference, signature and idempotency key.

### 5.2 HID exception

Human-interface devices that present as keyboards or serial ports may require a local adapter. The exception is explicit and audited; it does not become a general bypass.

## 6. Offline execution

### 6.1 Three local tables

- **Grant cache** — unexpired, signed Grants valid for this device.
- **Command queue** — accepted commands awaiting execution or replay.
- **Result/evidence queue** — outcomes and evidence awaiting upload.

Offline execution is allowed only inside a pre-authorized envelope and time window. When the window expires, the device fails closed.

## 7. Device data and invariants

- Device identity is anchored in a key pair; commands are signed.
- A command is executed at most once per idempotency key.
- The device never invents business authorization.
- Every physical action produces evidence or an explicit failure record.
- Clock skew is bounded; expired Grants are rejected.

## 8. Failure modes

Disconnected, duplicate command, partial physical action, paper out, device reboot, clock drift, revoked Grant, tampered command and replay attack. Each has a defined detection and safe-state response.

## 9. Relationship to the operational runtime

The operational runtime creates tasks and requests; the device runtime is one provider of physical capabilities. The operational runtime does not need to know device protocols, and the device does not need to understand business goals.

## 10. Mobile exception

Mobile devices may combine human interaction, camera, location and network access. They still use the same identity, Grant and evidence model; mobile is a UI and sensor surface, not a governance exception.

## 11. Boundaries

This document defines the runtime and device architecture, not every vendor protocol. Protocol adapters are replaceable; the authority, idempotency and evidence model is not.
