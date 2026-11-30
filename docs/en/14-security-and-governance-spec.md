# 14 · Security and Governance Technical Specification

**Chinese original:** [../zh/14-安全与治理技术规范.md](../zh/14-安全与治理技术规范.md)

This document turns the unified security architecture into implementable models, APIs and invariants. It covers identity, credentials, sessions, policy, execution grants, risk, delegation, error handling and the test matrix.

## 1. Common conventions

### 1.1 Scope

Identity, policy, grant, risk and delegation, plus their APIs and invariants. EEP protocol semantics remain in 04; device runtime remains in 07; the control-plane architecture remains in 13.

### 1.2 Identifiers and subjects

All entities use stable IDs scoped by tenant. Subjects are typed: `human`, `agent`, `service`, `device`, `external`. A subject is never identified only by a display name.

### 1.3 Time, version and signature

All timestamps are UTC ISO-8601. Every policy, grant and delegation carries a version and validity window. Security decisions are signed; enforcement verifies the signature and version before acting.

### 1.4 Error model

Errors are typed and stable: unauthenticated, unauthorized, grant expired, grant revoked, policy stale, risk too high, delegation exceeded, approval required, conflict and internal. Errors do not leak secrets or policy internals.

### 1.5 Data ownership

Security Domain owns identity, role, permission, policy, delegation, device trust and security audit. EEP owns execution grant instances. Governance owns accountability records. References use IDs; facts are not duplicated.

## 2. Identity and credential

### 2.1 Identity model

An identity has ID, type, tenant, display name, status, attributes, roles, trust level, creation source and lifecycle timestamps. Human identities link to an IdP subject; agent identities link to a provider and model/runtime version.

### 2.2 Credential model

Credentials are typed (password, OIDC token, API key, mTLS certificate, device key), hashed or stored in a secret manager, scoped, expiring and rotatable. Plaintext credentials are never logged.

### 2.3 Session model

A session binds subject, tenant, authentication method, issued-at, expires-at, CSRF token, device fingerprint and revocation state. Sessions are revocable; privilege changes invalidate or downgrade them.

### 2.4 Agent identity invariants

- One agent, one identity.
- An agent cannot hold a human credential.
- An agent cannot mint another identity.
- An agent’s scope is a subset of its owner’s authority.
- An agent’s execution budget is explicit.
- Revoking the agent revokes its active grants and sessions.

### 2.5 Authentication context

The context carries subject, tenant, roles, authentication strength, session ID, source network and trust signals. It is passed to policy evaluation but cannot be forged by the caller.

### 2.6 Lifecycle and revocation

`invited → active → suspended → revoked → archived`. Revocation is immediate for new requests and propagated to caches and edge nodes. Leaver events revoke sessions, API keys, grants and delegations.

### 2.7 Identity API

`POST /v1/identities`, `GET /v1/identities/{id}`, `POST /v1/identities/{id}/suspend`, `POST /v1/identities/{id}/revoke`, `POST /v1/sessions`, `DELETE /v1/sessions/{id}`, `POST /v1/apikeys`, `DELETE /v1/apikeys/{id}`.

## 3. Policy engine

### 3.1 Policy model

A policy has ID, version, tenant, effect (`allow` / `deny` / `escalate`), subject selector, resource selector, action selector, condition (ERL), obligations and priority. Policies are immutable once published; changes create a new version.

### 3.2 Context and ERL

The decision context exposes `actor`, `requester`, `authorizer`, `owner`, `grant`, `risk`, `relationship`, `context`, `tenant` and `now`. Conditions use ERL/1.0.

### 3.3 Decision request and response

Request: subject, resource, action, context, policy version. Response: decision, determining policy, obligations, ttl and signature. A stale policy version returns `policy_stale` rather than silently evaluating old rules.

### 3.4 Combining algorithm

Deny-overrides by default. Explicit deny wins; escalation is treated as deny until approval; allow requires at least one matching allow and no deny. Conflicts are logged.

### 3.5 Obligations

Obligations include mask field, require approval, require evidence, limit amount, enforce time window, log at a higher tier and notify an owner. The enforcement point must apply them or deny.

### 3.6 Policy lifecycle

`draft → tested → approved → active → deprecated → retired`. Policy changes are compiled, tested against a decision corpus and canaried like model changes.

### 3.7 Decision caching

Caching is allowed only with a bounded TTL, policy version and revocation check. A cached allow must be invalidated on subject, role, policy or tenant-state change.

### 3.8 Policy API

`POST /v1/policies`, `POST /v1/policies/{id}/versions`, `POST /v1/policies/{id}/activate`, `POST /v1/decisions`, `GET /v1/decisions/{id}`.

## 4. Execution Grant

### 4.1 Grant model

A grant contains grant ID, tenant, subject, issuer, capability, target, command, scope, amount limit, time window, risk tier, approval chain, delegation chain, policy version, signature and status.

### 4.2 State machine

`issued → approved → active → consumed | expired | revoked | rejected`

### 4.3 Issuance algorithm

1. Authenticate subject and issuer.
2. Evaluate policy and risk.
3. Verify delegation chain and remaining limits.
4. Collect required approvals.
5. Sign the grant with policy version and expiry.
6. Persist and return the grant.

### 4.4 Recheck algorithm

At execution: verify signature, tenant, subject, capability, target, command, time window, policy version, revocation state, risk tier, approval validity and remaining delegation. Any mismatch denies.

### 4.5 Approval

Approval is a first-class action with approver identity, decision, timestamp, comment and evidence. Approval cannot be inferred from silence. High-risk grants require separation of duties.

### 4.6 Revocation

Revocation is immediate, signed and propagated. A consumed grant cannot be un-consumed; compensation is a new business action, not a grant rollback.

### 4.7 Grant API

`POST /v1/grants`, `POST /v1/grants/{id}/approve`, `POST /v1/grants/{id}/reject`, `POST /v1/grants/{id}/revoke`, `POST /v1/grants/{id}/verify`, `GET /v1/grants/{id}`.

### 4.8 Invariants

- No execution without a valid grant.
- A grant never exceeds the issuer’s authority.
- A grant is single-use unless explicitly reusable and bounded.
- A grant never transfers accountability.
- A grant is rechecked at execution time.

## 5. Risk engine

### 5.1 Inputs

Subject trust, capability risk, target sensitivity, amount, data classification, anomaly signals, time, location, device trust and history.

### 5.2 Features

Deterministic features first; model-based scores are advisory and versioned. Every feature has provenance.

### 5.3 Hard rules and tiers

Hard rules can force deny or escalate regardless of score: sanctions, forbidden data movement, amount above absolute limit, revoked identity, untrusted device. Risk tiers are low, medium, high and critical.

### 5.4 Output

Decision recommendation, tier, reasons, contributing features and required obligations. The risk engine recommends; the policy engine decides; the enforcement point applies.

### 5.5 RiskPolicy

Risk thresholds and hard rules are policies, versioned and approved like other policies. They are not hard-coded constants scattered across services.

### 5.6 Risk API

`POST /v1/risk/evaluate`, `GET /v1/risk/policies`, `POST /v1/risk/policies/{id}/versions`.

## 6. Delegation chain

### 6.1 Delegation model

A delegation has delegator, delegate, scope, remaining limits, depth, expiry, approval requirements and revocation state.

### 6.2 Authorization algebra

The effective authority of a chain is the intersection of every link’s scope and the remaining global limits. Delegation can only narrow, never widen.

### 6.3 Issuance

A delegation is issued only if the delegator has the authority, the delegate is eligible, the scope is explicit and the chain depth remains within policy.

### 6.4 Depth, fan-out and approval rights

Policy bounds chain depth and fan-out. Approval rights are not delegable unless explicitly marked. Separation-of-duties constraints apply across the chain.

### 6.5 Revocation

Revoking a link revokes all downstream grants and delegations derived from it. Propagation is signed and audited.

### 6.6 Chain verification

Verification walks the chain, checks signatures, scope intersection, remaining limits, expiry, revocation and separation-of-duties constraints.

### 6.7 Delegation API

`POST /v1/delegations`, `POST /v1/delegations/{id}/revoke`, `GET /v1/delegations/{id}`, `POST /v1/delegations/{id}/verify`.

## 7. API specification

### 7.1 Common rules

Tenant-scoped, authenticated, idempotent where mutating, versioned, paginated, rate-limited and audited. Errors use stable codes and correlation IDs.

### 7.2 Endpoint summary

Identity, session, API key, policy, decision, grant, risk and delegation endpoints as listed above, plus audit export and tenant administration.

### 7.3 Recheck example

```http
POST /v1/grants/{id}/verify
{
  "tenant": "clinic",
  "subject": "agent:front-desk",
  "capability": "sales_order.confirm",
  "target": "SO-1001",
  "command": "ConfirmSalesOrder",
  "request_id": "exec-001"
}
```

### 7.4 Failure handling

Deny by default. Distinguish authentication failure, authorization denial, expired grant, revoked grant, stale policy, risk escalation, approval required and internal error. Never return a generic success when verification failed.

## 8. Invariants and tests

### 8.1 Non-negotiable invariants

1. Identity is not permission.
2. Capability is not authorization.
3. Execution success is not business outcome.
4. No grant, no execution.
5. Delegation narrows, never widens.
6. Revocation propagates.
7. Policy version is checked.
8. Every decision and execution is auditable.

### 8.2 Test matrix

Positive/negative authorization, expired and revoked grants, stale policy, risk escalation, delegation depth, separation of duties, tenant isolation, replay, idempotency, cache invalidation, edge offline expiry, audit-chain integrity and privilege escalation attempts.

### 8.3 P0 implementation order

Identity and sessions → policy decision → grant issue/verify → risk hard rules → delegation chain → audit → UI evidence.

## 9. Boundaries

### 9.1 Implementation status

The current kernel implements static/JWT/OIDC/mTLS authentication, policy decisions, signed grants, approval, delegation, risk tiers, tenant isolation, audit and preflight gates. External IdP, HSM and advanced risk models remain integration points.

### 9.2 Out of scope

This specification does not define tax law, industry compliance certification, a general-purpose identity provider or a full SIEM. It defines the security and governance contract the EOI kernel enforces.
