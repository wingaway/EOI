# 13 · Unified Security Architecture

**Chinese original:** [../zh/13-统一安全架构.md](../zh/13-统一安全架构.md)

Traditional ERP security asks who can log in, see data and operate a function. EOI must also answer: may an AI read enterprise data? May an agent create an order or payment? May authority be delegated? Can a model rule cause a wrong transaction? Can an edge node forge a result? Can the enterprise keep operating after disconnection?

Security is therefore the precondition for participating in real operations, not a feature module.

**Security is not a sixth layer.** It consists of a Security Control Plane spanning all layers, a Security Enforcement Plane embedded at every execution point, and an AI Security Intelligence layer that only analyzes and advises.

## 1. Three non-negotiable principles

| Principle | Meaning | Failure mode |
|---|---|---|
| **Identity is not permission** | Proving that an agent is registered does not grant access to all data or actions | One system account represents every agent |
| **Capability is not authorization** | A provider declaring a capability does not allow it to act for this tenant, goal or object | Treating the manifest as a passport |
| **Successful execution is not a valid business outcome** | Provider success proves only that the request completed; the business fact still needs verification, evidence and accountability | Writing `success: true` as “order confirmed” |

The final principle:

> **Identity establishes trust. Authorization defines boundaries. Governance assigns responsibility. Deterministic execution enforces rules. Verification establishes truth. Audit preserves accountability.**

## 2. Architecture position: one control plane, one enforcement plane, one analysis layer

```
Security Control Plane (SCP)
Identity · Policy · Authorization · Risk · Data Protection · Trust
        │ signed decisions, policy versions, revocation state
        ▼
Security Enforcement Plane (SEP)
API Gateway · Compiler · Business Runtime · EEP
Tool Gateway · Edge Node · Database / Storage
        │ security events, evidence, accountability records
        ▼
Audit & Accountability

AI Security Intelligence (ASI)
Consumes events and produces findings; it cannot change policy or block directly.
```

Three boundary rules:

1. **The control plane does not execute business transactions.** It answers whether, on what basis, for how long and with which approval.
2. **The enforcement plane does not reinterpret policy.** It enforces the signed decision; if context changed, it denies or re-requests.
3. **The analysis layer has no blocking authority.** AI may detect, explain and predict risk; freezing an identity, revoking a Grant or isolating a node is done by the SCP under policy.

### 2.1 Relationship to existing documents

- 01 defines the five layers; security crosses L4/L5 and forms a control plane in product L6.
- 03 defines compile-time security checks and runtime enforcement.
- 04 defines Grant, Session, Result and Accountability semantics.
- 07 defines device execution and offline authorization.
- 10 places the Security Control Plane inside Governance, not as a ninth module group.
- 12 provides the expression language for ABAC conditions; ReBAC relations are pre-resolved into boolean facts.

**Single source of truth:** identities, roles, permissions, policies, delegation, device trust and security audit belong to the Security Domain; Execution Grant instances belong to the EEP `execution` schema; accountability records are produced by EEP and owned by Governance. They reference each other by ID and do not duplicate permission facts.

## 3. Eight defense lines

| # | Defense line | Question | Owner | Main enforcement points |
|---|---|---|---|---|
| 1 | Identity Security | Who is accessing | Identity Service | API, EEP, Edge |
| 2 | Access Control | What may be accessed | Policy Engine | API, Runtime, Database |
| 3 | Execution Authorization | Is this execution allowed | Authorization + EEP | EEP, Tool Gateway |
| 4 | Data Security | Where may data go | Data Protection | Database, Storage, AI Gateway |
| 5 | AI & Agent Security | What will the agent do | Agent Runtime + Tool Gateway | Agent Sandbox |
| 6 | Runtime & Infrastructure Security | Is the environment trustworthy | Platform / Edge | API, Cloud, Edge |
| 7 | Monitoring & Audit | What happened and who owns it | Security Audit | All execution points |
| 8 | Resilience & Recovery | Can the business continue after failure | Infrastructure | Backup, Edge, Manual takeover |

The eight lines are eight checkpoints in one request chain, not eight modules. Failure of one must not cause loss of control over the whole enterprise.

## 4. Identity security

EOI supports at least five executor classes, each with distinct identity requirements:

| Executor | Identity example | Requirement |
|---|---|---|
| **Human** | Employee, manager, auditor | MFA, session management, joiner/mover/leaver, immediate revocation |
| **AI Agent** | Research, planning, monitoring agent | Independent identity, manifest, scope, execution budget |
| **Business Software** | ERP, CRM, WMS | Service identity, short-lived credentials, rotation |
| **External Service** | Supplier API, third party | Mutual authentication, interface authorization, data-processing agreement |
| **Physical Device** | Scanner, printer, industrial device | Device certificate, device identity, node trust state |

Every agent gets its own identity. Do not share one system account across agents. An agent identity binds provider ID, tenant, credentials, manifest, authorization scope, execution budget, runtime version and audit record. This allows one agent to be frozen or revoked without affecting others.

## 5. Access control

Access control combines RBAC, ABAC and ReBAC:

- **RBAC** for stable role bundles.
- **ABAC** for context such as tenant, amount, time, risk tier and data classification.
- **ReBAC** for relationship-based access, with relations pre-resolved into boolean facts.

Policy is versioned and evaluated by a policy decision point. The enforcement point applies obligations such as masking, approval or audit. The UI never decides access.

## 6. Execution authorization

A capability may exist without being authorized. Every execution requires an Execution Grant with:

- subject, issuer and tenant;
- capability, target and command;
- scope, amount and time window;
- risk tier and required approvals;
- delegation chain and remaining limits;
- policy version and signature.

Grants are single-use by default, rechecked at execution time and revocable. An agent cannot widen its own scope; a delegated chain cannot exceed the delegator’s remaining authority.

## 7. Data security

Data is classified (public, internal, confidential, restricted), labeled, encrypted in transit and at rest, and governed by purpose limitation. AI gateways apply redaction and policy before sending data to a model. Logs and evidence must not leak secrets or personal data.

## 8. AI and agent security

- Agents run in a sandbox with explicit tool allow-lists.
- Tool calls go through the Tool Gateway and EEP.
- Prompts, retrieved documents and model outputs are untrusted input.
- Agents cannot directly write the transaction database.
- High-risk actions require human approval or a stronger Grant.
- Agent behavior is observable, bounded and kill-switchable.

## 9. Runtime and infrastructure security

Threats include compromised credentials, vulnerable dependencies, misconfigured storage, lateral movement, supply-chain attacks and edge tampering. Controls include signed builds, least-privilege service accounts, network segmentation, secret rotation, host hardening, database RLS, audit logging and preflight checks that reject unsafe production configuration.

## 10. Monitoring and audit

Every execution point emits security events: authentication, authorization decision, grant issuance, execution, data access, policy change, admin action and anomaly. Events are append-only and hash-chained. Audit supports investigation, dispute resolution and regulatory evidence.

## 11. Resilience and recovery

Security includes the ability to keep operating: backups, PITR, HA, degraded modes, manual takeover, offline device envelopes and tested recovery. An enterprise that stops operating after a security event has not been secured; it has been disabled.

## 12. Security control plane services

Identity Service, Policy Engine, Authorization Service, Risk Service, Data Protection Service and Trust Service. They expose signed decisions and revocation state; they do not execute business commands.

## 13. Responsibilities

- Product teams own secure design and evidence.
- Security owns policy, identity trust and investigation.
- Platform owns hardening, patching and recovery.
- Every accountable owner owns the risk of the capabilities they authorize.
- AI Security Intelligence advises; it does not own enforcement.

## 14. Principles summary

1. No shared identity across agents.
2. No execution without a Grant.
3. No policy interpretation at the edge.
4. No data leaving its classification boundary without control.
5. No high-risk action without evidence.
6. No audit gap.
7. No production deployment that fails preflight.
8. No recovery plan that has not been rehearsed.
