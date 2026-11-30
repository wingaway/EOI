# Security Policy

## Supported versions

The `main` branch is the supported development line. Security fixes are applied there; tagged releases receive fixes at the maintainers’ discretion.

## Reporting a vulnerability

**Do not open a public issue.**

Use GitHub’s private vulnerability reporting on the repository:

1. Open the **Security** tab.
2. Choose **Report a vulnerability**.
3. Include the affected component, version/commit, reproduction steps, impact and any suggested mitigation.

If private reporting is unavailable, contact the maintainer through the address listed on the GitHub profile `wingaway`. Encrypt sensitive material when possible.

## What to expect

- Acknowledgement within 5 business days.
- An initial assessment and severity classification within 10 business days.
- A coordinated disclosure timeline based on exploitability and impact.
- Credit in the advisory unless you ask to remain anonymous.

## Scope

In scope:

- authentication and session handling;
- authorization, grants, delegation and policy bypass;
- tenant isolation and row-level security;
- credential storage, signing and key handling;
- injection, SSRF, path traversal and deserialization;
- audit-chain tampering;
- privilege escalation through the API or UI;
- supply-chain and build integrity.

Out of scope:

- vulnerabilities in third-party services not controlled by this project;
- denial of service caused solely by unrealistic resource exhaustion without a design flaw;
- social engineering;
- issues requiring a already-compromised host or database owner credentials;
- reports without a reproducible impact.

## Secure deployment expectations

- Set `EOI_ENV=production` and pass `eoi-core preflight`.
- Never use default tokens or the local KMS in production.
- Terminate TLS before the service and enable secure cookies.
- Use real OIDC and rotate secrets.
- Sign model and grant packages.
- Keep PostgreSQL RLS enabled and use a non-owner application role.
- Archive audit records off the primary database.
- Rehearse backup, restore and promotion.

## Disclosure

We aim to publish an advisory after a fix is available and deployers have had a reasonable window to upgrade. We will not disclose reporter identity without consent.
