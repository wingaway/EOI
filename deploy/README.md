# EOI Core native deployment

EOI Core runs as a native binary with PostgreSQL 17 and nginx in front. There
is no container runtime, no Compose file and no Dockerfile. The application
process is stateless; PostgreSQL is the only stateful service.

The core is industry-neutral. The bundled `sales_order` pack is a demonstration
and regression fixture, not part of the kernel contract.

## Components

- `eoi-core` — HTTP API, operator console, provider outbox worker, migrations
- PostgreSQL 17 — model/entity state, grants, audit, plans, usage, invoices,
  provider jobs, sessions and API keys, shared rate-limit buckets
- nginx — TLS termination, edge request limiting, `/auth/` and `/v1/` routing
- `eoi-provision` — one-shot tenant and domain-pack bootstrap

## Linux install

Build and install the binary, state directory and systemd units:

```bash
go build -o bin/eoi-core ./cmd/eoi-core
sudo PREFIX=/opt/eoi-core STATE=/var/lib/eoi-core bash ./deploy/install-linux.sh
```

Edit `/etc/eoi-core/eoi-core.env`. At minimum change the PostgreSQL passwords,
`EOI_STATIC_TOKEN` (evaluation only), and `EOI_TENANT_ID`/`EOI_TENANT_PLAN` used
by `eoi-provision`.

Create the least-privilege application role once:

```bash
sudo -u postgres env POSTGRES_APP_PASSWORD='change-me' POSTGRES_DB=eoi_core \
  psql -v ON_ERROR_STOP=1 -f deploy/postgres/01-app-role.sh
```

Run migrations and bootstrap the tenant:

```bash
sudo -u eoi /opt/eoi-core/current/eoi-core migrate -dsn "$EOI_PG_OWNER_DSN"
sudo systemctl enable --now eoi-provision
sudo systemctl enable --now eoi-core
```

## Production preflight

Set `EOI_ENV=production` in `/etc/eoi-core/eoi-core.env` and run the release
gate before starting or restarting:

```bash
sudo -u eoi EOI_ENV=production /opt/eoi-core/current/eoi-core preflight \
  -config /etc/eoi-core/eoi-core.env
```

`serve` runs the same gate when `EOI_ENV=production` (or `EOI_PROFILE=production`)
and refuses to start on any error. Hard failures include static auth/default
tokens, local KMS, unsigned models, missing signing keys, legacy grants,
missing or unwritable audit archive, wildcard tenants, in-memory rate limits,
default PostgreSQL credentials, Stripe test keys and insecure OIDC settings.
Missing Stripe, alert webhook, in-process TLS and device-signature enforcement
are warnings, not hard failures.

## Releases and rollback

`install-linux.sh` installs the first release under
`/opt/eoi-core/releases/<release>` and points `/opt/eoi-core/current` at it.
The systemd units always execute `current/eoi-core`, so a release swap is a
symlink change plus a restart.

Build a new binary, run any migrations explicitly, then publish:

```bash
go build -o bin/eoi-core ./cmd/eoi-core
sudo -u eoi /opt/eoi-core/current/eoi-core migrate -dsn "$EOI_PG_OWNER_DSN"
sudo VERSION=2026-11-29-1 bash deploy/release-linux.sh
```

The release script:

1. copies the binary into a new versioned directory;
2. switches `current`;
3. restarts `eoi-core`;
4. polls `/readyz` for up to 30 seconds;
5. on failure, switches `current` back to the previous release and restarts;
6. keeps the newest `KEEP` releases (default 5).

A failed migration is not automatically reversible by the binary rollback;
restore from the base backup/PITR path if a schema change must be undone.

nginx validation and start:

```bash
sudo mkdir -p /etc/eoi-core/certs /etc/eoi-core/logs /etc/eoi-core/temp
sudo cp deploy/nginx.conf /etc/eoi-core/nginx.conf
sudo cp deploy/mime.types /etc/eoi-core/mime.types
sudo cp deploy/certs/fullchain.pem deploy/certs/privkey.pem /etc/eoi-core/certs/
sudo nginx -t -p /etc/eoi-core -c /etc/eoi-core/nginx.conf
sudo systemctl reload nginx   # after wiring this file into /etc/nginx/nginx.conf
```

For a local evaluation without nginx, `eoi-core serve -config .env` listens on
`127.0.0.1:8099`; open `http://127.0.0.1:8099/ui/`.

## Windows install

The binary and PowerShell service wrapper are native. NSSM (or another service
host) is required to run `eoi-core` as a Windows service; the scripts install
the service definition and expect NSSM on `PATH`.

```powershell
go build -o bin\eoi-core.exe ./cmd/eoi-core
.\deploy\windows\install-service.ps1 -Nssm C:\tools\nssm.exe
```

## Configuration

`serve -config <file>` reads `KEY=VALUE` lines before flag parsing. Explicit
flags override file values. The same keys are available as environment
variables, which systemd also loads through `EnvironmentFile`.

Required:

- `EOI_PG_DSN` — `eoi_app` DSN; startup verifies RLS is not bypassed
- `EOI_TENANTS` — comma-separated tenant IDs that may serve traffic

Authentication:

- `EOI_AUTH=static` — local evaluation only. `EOI_PERMISSIONS` optionally
  overrides the static operator's default permission set; the local pilot
  config adds `platform.admin` only to exercise tenant suspend/restore.
  Production must use a separate platform administrator identity, never a
  tenant administrator.
- `EOI_AUTH=jwt` plus `EOI_OIDC_ISSUER` / `EOI_JWKS_URL`, audience and claim
  mapping — machine or browser-facing JWT
- OIDC browser login is enabled by `EOI_OIDC_CLIENT_ID`, client secret,
  redirect URL and `EOI_SESSION_SECRET` (32+ bytes). `/auth/*` is always
  mounted; when disabled `/auth/config` returns `enabled:false` and
  `/auth/session` returns a JSON 401. Client/claim contract and Keycloak setup
  are in `deploy/oidc/README.md`.

KMS for provider credentials:

- `EOI_KMS=local` — versioned AES-256-GCM key file, `EOI_KMS_KEY_FILE`
- `EOI_KMS=vault` — Vault Transit, `EOI_VAULT_ADDR/TOKEN/KEY`
- `EOI_KMS=aws` — AWS KMS via SigV4, `EOI_AWS_REGION/KMS_KEY_ID/...`

The local key file is not an HSM. For an HSM-backed deployment use Vault
Transit with an HSM seal, or a cloud KMS backed by a managed HSM; direct
PKCS#11 is not implemented in this repository.

Online payment:

- `EOI_STRIPE_SECRET_KEY` and `EOI_STRIPE_WEBHOOK_SECRET` enable Stripe
  Checkout and the signed webhook
- `EOI_BILLING_SUCCESS_URL` / `EOI_BILLING_CANCEL_URL` are the browser
  return URLs
- `EOI_STRIPE_API_BASE` defaults to `https://api.stripe.com`; the test suite
  points it at a local fake Stripe server
- leave the secret empty to keep the invoice ledger manual

Rate limiting:

- `EOI_RATE_STORE=postgres` (default) uses the shared PostgreSQL token bucket
  and is authoritative across API instances
- `EOI_RATE_STORE=memory` is a single-process fallback for development
- per-plan `rate_limit` and `rate_burst` come from `tenant_plan`; the global
  `EOI_RATE_LIMIT/BURST` is only a fallback

Tenant status cache:

- `EOI_TENANT_STATUS_TTL=2s` is the hard upper bound on tenant suspend/resume
  staleness. Set `0` to disable the cache and read PostgreSQL on every request.
- `EOI_TENANT_STATUS_LISTEN=true` keeps a dedicated PostgreSQL `LISTEN
  eoi_tenant_status` connection. `SetTenantStatus` emits `NOTIFY` after the
  status update commits; `internal/tenantstatus` invalidates the local entry.
- On listener disconnect the cache is cleared and the listener reconnects. If a
  notification is lost, the TTL still bounds propagation.
- `/metrics` exposes `eoi_tenant_status_cache_{hits,misses,loads,errors,invalidations}_total`,
  `entries`, `oldest_age_seconds` and `ttl_seconds`. The production SLO is
  "suspend/resume effective within 2.5s across instances"; the local two-instance
  drill measured 10.1–15.0ms.

Provider worker:

- `EOI_PROVIDER_WORKER=true` starts the outbox worker in the API process
- `EOI_PROVIDER_INTERVAL` controls polling seconds
- each poll gives active tenants a fair share of the batch and rotates the
  starting tenant, so one noisy tenant cannot consume the whole worker
- outbound requests use HMAC-SHA256, `Idempotency-Key` and request IDs; 5xx,
  408 and 429 retry with backoff, other failures are terminal
- retry-exhausted jobs become `dead_letter` and are visible through the tenant
  and platform job APIs; retries are allowed only for `failed`/`dead_letter`
  jobs, never for succeeded jobs

Execution closure and contracts:

- `CompleteJob` validates the capability output before closing the
  `operating_task`, releases dependent tasks, and recomputes the outcome
- capability contracts declare required input/output fields; a missing field
  rejects enqueue, and a missing output marks the job `contract_violation`
- `POST /v1/tenants/{tenant}/operating-tasks/{task}/dispatch` accepts
  `input`; persisted task input is merged with caller input

Agent loop:

- `POST /v1/tenants/{tenant}/agent-runs/{run}/auto` plans and executes steps
  until done, `MaxSteps`, or budget exhaustion
- every step is checked against the run state, profile, tool allowlist,
  step limit and budget before the tool is invoked
- requires an OpenAI-compatible completer; without one the route returns 409

Audit archive and device signatures:

- `EOI_AUDIT_ARCHIVE_DIR` enables the append-only file store; each object is
  write-once, checksummed and recorded in `manifest.jsonl`
- `EOI_AUDIT_RETENTION_DAYS` defaults to 365
- `EOI_REQUIRE_DEVICE_SIGNATURE=1` rejects unsigned device actions even for
  legacy devices; Ed25519 devices are always signature-checked and each
  challenge is single-use
- the file store is not S3 Object Lock; use a compliance bucket for production
  WORM retention

LLM:

- `EOI_LLM_ENDPOINT` plus `EOI_LLM_MODEL` enables the OpenAI-compatible
  completer for enterprise understanding and model drafts
- `EOI_LLM_API_KEY` is optional
- empty endpoint keeps the deterministic fallback path

## Commercial control plane

Plans are seeded in `003_commercial.sql`:

| Plan | Executions/month | Seats | Rate | Burst | Price |
| --- | ---: | ---: | ---: | ---: | ---: |
| free | 1,000 | 3 | 10 rps | 20 | $0 |
| team | 25,000 | 25 | 50 rps | 100 | $299 |
| enterprise | unlimited (`-1`) | 100 | 200 rps | 400 | custom |

`Execute` reserves the monthly execution quota atomically before state change;
exhaustion returns HTTP 402. Tenant billing, usage, invoices and API keys are
under `/v1/tenants/{tenant}/...`; platform overview, plans, tenant plan/status,
invoices and provider-job retry are under `/v1/platform/...` and require the
`platform.admin` permission.

Commercial gates:

- adding an active organization member checks the plan seat quota; over quota
  returns HTTP 402
- `api_keys` and `sso` plan features are enforced on API-key creation and SCIM
  user provisioning; a disabled feature returns HTTP 403
- `POST /v1/platform/invoices/generate` creates subscription invoices for
  active plans with a monthly price; it is idempotent per billing period
- seat usage counts active `organization_member` rows, not SCIM users

Invoices are a platform ledger. Platform operators can create, mark paid or
void an invoice. A tenant administrator can start an online payment for an open
invoice from the billing tab (`POST /v1/tenants/{tenant}/billing/checkout`).

Online payment uses Stripe Checkout:

- set `EOI_STRIPE_SECRET_KEY` and `EOI_STRIPE_WEBHOOK_SECRET`
- set `EOI_BILLING_SUCCESS_URL` / `EOI_BILLING_CANCEL_URL` to the public UI
- register `https://<host>/billing/stripe/webhook` in Stripe
- the webhook checks `Stripe-Signature` with a five-minute timestamp window,
  verifies invoice amount/currency, and is idempotent on invoice state
- the checkout request uses `Idempotency-Key: eoi-invoice-<invoice_id>`

When Stripe is not configured, checkout returns HTTP 503 and the manual ledger
continues to work. Tax calculation, refunds, dunning and tenant self-service
signup are still outside this repository.

## HA and PITR

The included baseline is one primary plus one streaming standby, with
continuous WAL archiving. Promotion is operator-driven; there is no automatic
leader election or fencing. This is deliberate: an un-fenced promotion can
split-brain.

1. Configure the primary:

   ```bash
   sudo REPL_PASSWORD=... bash deploy/postgres/primary-setup.sh
   ```

2. Build the standby on a second host:

   ```bash
   sudo PRIMARY_HOST=primary.internal REPL_PASSWORD=... \
     PGDATA=/var/lib/postgresql/17/standby \
     bash deploy/postgres/standby-init.sh
   sudo pg_ctlcluster 17 standby start   # or pg_ctl -D ...
   ```

3. Verify replication from the primary:

   ```bash
   sudo MAX_LAG_SECONDS=30 bash deploy/postgres/verify-replication.sh
   ```

4. On primary loss, fence the old primary (power/network/STONITH), promote the
   standby, then move the application DSN or VIP:

   ```bash
   sudo bash deploy/postgres/promote.sh
   ```

5. Take base backups on a schedule:

   ```bash
   sudo bash deploy/postgres/backup-base.sh
   ```

6. Restore to a point in time into a separate data directory and port:

   ```bash
   sudo BASE_BACKUP=/var/backups/eoi-core/base-... \
     TARGET_TIME='2026-11-29 03:15:00+00' \
     RESTORE_DATA=/var/lib/postgresql/17/restore \
     bash deploy/postgres/restore-pitr.sh
   ```

Archive every WAL segment to durable object storage in production; the
example `archive_command` writes to a local directory. Define RPO/RTO before
choosing synchronous versus asynchronous replication. The application is
stateless, so API instances can be scaled behind nginx without sticky sessions
when OIDC session cookies are shared and the rate store is PostgreSQL.

## Operations

- Liveness `GET /healthz`, readiness `GET /readyz`
- Metrics `GET /metrics`; nginx returns 404 publicly, scrape privately
- Alert webhook: set `EOI_ALERT_WEBHOOK_URL`; every `EOI_ALERT_INTERVAL`
  seconds the process checks database readiness and failed/dead-letter
  provider jobs, posts JSON `{severity, code, message, tenant_id, fields}`, and
  suppresses duplicates for `EOI_ALERT_COOLDOWN` minutes. If
  `EOI_ALERT_WEBHOOK_SECRET` is set, the body is signed with
  `X-EOI-Signature: sha256=<hex>`
- Recommended SLO baseline: 99.9% monthly availability measured by `/readyz`;
  page on `database_unavailable`, acknowledge `provider_dead_letter` within
  one business day. Prometheus rules, Grafana panels and triage steps are in
  `deploy/observability/` (`README.md` is the runbook).
- Structured request logs from `eoi-core`; nginx access/error logs
- Backups: `deploy/postgres/backup-base.sh` plus WAL archive; restore drills
  must be run against a separate directory, never the live primary
- Migrations: `eoi-core migrate -dsn <owner-dsn>` as schema owner, never
  `eoi_app`
- `eoi_app` must remain `NOSUPERUSER NOBYPASSRLS`; startup refuses to serve if
  RLS is bypassed

## Pilot observability and drills

- `GET /metrics` exposes Prometheus counters plus
  `eoi_http_request_duration_seconds` histogram. Route labels use Go 1.22
  patterns so raw tenant IDs never become label values.
- HTTP access logs are JSON and include `trace_id`, `method`, `route`, `status`,
  `duration_ms`, `response_bytes`, `tenant` and `remote_ip`. An inbound
  `X-Request-ID` is validated and echoed; otherwise a trace ID is generated.
- Entity listing supports keyset pagination with `paged=1` and `page_token`;
  the response carries `next_page_token`.
- The local pilot uses Dex as a real OIDC issuer
  (`deploy/oidc/dex-config.yaml`). Dex's in-memory store and static test user
  are lab-only; replace with the enterprise IdP before production.
- Windows pilot drills: `scripts/backup_daily.ps1`,
  `scripts/backup_restore_drill.ps1`, `scripts/ha_failover_drill.ps1`,
  `scripts/security_review.ps1`. They never touch the live primary for HA
  (isolated ports 55440/55441) and restore into a temporary database.
- End-to-end gate: `scripts/verify_p0_p1.ps1` writes
  `artifacts/verification.json`; `scripts/verify_p2.ps1` writes
  `artifacts/p2_verification.json`; `scripts/verify_p3a.ps1` writes
  `artifacts/p3a_verification.json`.
- P2 adds `GET /v1/tenants/{tenant}/audit/export` (`format=json|csv`,
  `limit=1..1000`, `X-EOI-Audit-Count`). Suspended tenants receive
  `403 tenant is suspended or unavailable` on tenant APIs and audit export;
  platform routes remain reachable for restore.
- P3-A adds a 2s tenant-status cache with `LISTEN/NOTIFY` invalidation. The
  local two-instance drill measured suspend/resume propagation of 10.1–15.0ms;
  the hard staleness bound is `EOI_TENANT_STATUS_TTL`. The cache is fail-closed
  and is exported through `/metrics`.
- `deploy/observability/` provides `prometheus.yml`, `alerts.yml`,
  `grafana-dashboard.json` and a SLO/alert runbook. `/metrics` must only be
  scraped over the private network; nginx returns 404 publicly.

## Verification

```bash
go vet ./...
go test ./... -count=1
go test -race ./... -count=1
npx --yes @redocly/cli@1.34.5 lint api/openapi.yaml
mkdir -p deploy/logs deploy/temp
nginx -t -p "$PWD/deploy" -c "$PWD/deploy/nginx.conf"
```

The CI workflow uses a native PostgreSQL service started on the runner, not a
Docker service container. Race tests run on Linux; Windows has no race runtime
with `CGO_ENABLED=0`.

## Known boundaries

- No automatic tax calculation, refunds, dunning or tenant self-service signup
- No direct PKCS#11/HSM adapter; use Vault Transit or cloud KMS
- No automatic PostgreSQL failover/leader election; manual fencing required
- Tenant-status propagation is validated on two local instances only; cross-AZ
  and cross-region propagation still need a real deployment drill
- Provider retries are exhausted into `dead_letter`; there is no separate
  operator bulk-replay queue or automatic dead-letter policy
- The bundled C2C sales-order pack is demonstration/regression data, not an
  industry module in the kernel
