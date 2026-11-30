# EOI Core observability runbook

This directory contains the pilot Prometheus scrape config, alert rules and
Grafana dashboard for `eoi-core`.

## SLO baseline

| SLI | Target | Measurement |
|---|---|---|
| Availability | 99.9% monthly | `up{job="eoi-core"} == 1` and non-5xx tenant API responses |
| Latency | p95 < 500ms | `eoi_http_request_duration_seconds` histogram |
| Error rate | 5xx < 5% | `eoi_http_requests_total{status=~"5.."}` |
| Rate limiting | 429 < 1% of traffic | `eoi_http_requests_total{status="429"}` |
| Tenant status propagation | suspend/resume < 2.5s across instances | `eoi_tenant_status_cache_ttl_seconds` bound + live drill |

The application exposes bounded route templates, so alert labels never
contain a raw tenant ID. Tenant attribution comes from JSON request logs via
`trace_id`, not from Prometheus labels.

## Deploy

1. Copy the files to the Prometheus host.
2. Set the scrape target in `prometheus.yml`; the default is the local pilot
   `127.0.0.1:18100`.
3. `prometheus.yml` already points `alerting.alertmanagers` at
   `127.0.0.1:9093` and loads `alerts.yml`; adjust both for non-local hosts.
4. Start Alertmanager with `alertmanager.yml`; it posts to the EOI relay at
   `127.0.0.1:18100/alerts/relay`, which journals every alert and can forward
   to `EOI_ONCALL_URL`.
5. Start Grafana with `GF_PATHS_PROVISIONING` pointing at
   `deploy/observability/grafana/provisioning`; the Prometheus datasource and
   `grafana-dashboard.json` are provisioned automatically, no manual import.

For nginx-fronted deployments, scrape `eoi-core` directly over the private
network or expose `/metrics` only to the monitoring host. Do not publish
`/metrics` on the public listener.

### Native start and supervision

`scripts/start_observability.ps1` starts Prometheus, Alertmanager and
(optionally) Grafana as detached processes, renders the scrape target and
absolute rule path, and writes `artifacts/p3b_observability_pids.json`.
Re-running the script creates a second set of processes; stop the recorded set
first with `-Stop`. The Alertmanager cluster listener is fixed at
`127.0.0.1:9095` so port 9094 stays available for the local webhook receiver.

```powershell
.\scripts\start_observability.ps1 -Prometheus .\tools\observability\prometheus-3.5.0.windows-amd64\prometheus.exe -Alertmanager .\tools\observability\alertmanager-0.28.1.windows-amd64\alertmanager.exe -Grafana .\tools\observability\grafana\grafana-12.4.2
.\scripts\verify_p3b.ps1 -RequireDrill
.\scripts\start_observability.ps1 -Stop
```

The relay at `POST /alerts/relay` is loopback-only. It appends every
Alertmanager delivery to `artifacts/oncall-relay.jsonl` before attempting any
forward. Set `EOI_ONCALL_URL` and `EOI_ONCALL_SECRET` to page a real on-call
service; without them the relay is journal-only. A relay that is down must not
be treated as "no alert"; Alertmanager retries and the missing
`alertmanager:status` check fails the verification.

### Alert drill

1. Start the service and observability processes.
2. Confirm `scripts/verify_p3b.ps1` reports `ok=true`.
3. Stop `eoi-core` (or block `/metrics` for longer than `for: 2m`).
4. Confirm `eoi-core-down` enters `firing` in Prometheus and arrives in
   `artifacts/oncall-relay.jsonl` (and at `EOI_ONCALL_URL`, when configured).
5. Restart `eoi-core`; confirm the alert resolves and the service is still
   scraped after a process restart.

Record the drill timestamp and alert IDs in the pilot log. Do not run this
drill on a tenant with live write traffic without announcing a maintenance
window.

## On-call checklist

- **First 5 minutes:** acknowledge, check `/healthz`, `/readyz`, `up{job="eoi-core"}`, and PostgreSQL.
- **Writes failing:** stop retrying write providers; inspect `request_result`, provider outbox and dead-letter queue; use the unknown-result queue before any replay.
- **Model change suspected:** identify the active release, compare with the previous version, roll back through the model release API, then verify a read-only workspace.
- **Tenant suspension:** check the `eoi_tenant_status` cache and LISTEN/NOTIFY listener; suspension must fail closed.
- **Escalation:** page the platform owner if the process cannot restart, the audit chain fails verification, or a tenant sees another tenant's data.

## Alert triage

### eoi-core-down

- Check `GET /healthz` and `GET /readyz` from the service host.
- Check PostgreSQL connectivity and the `eoi-core` systemd unit.
- If only `/metrics` is down, check the nginx route and monitoring allowlist.
- Escalate to the on-call platform owner if the process is not restarting.

### http-5xx

- Find the failing route from structured logs:
  `jq 'select(.event=="http_request" and .status>=500)' artifacts/serve.log`
- Group by `route` and `trace_id`; correlate with the `X-Request-ID` response.
- Check recent model releases, policy changes and connector sync runs.
- Roll back the last model release if 5xx started after activation.

### latency

- Compare p95 with the request rate; a rate spike can be capacity, not a bug.
- Check PostgreSQL slow queries and pool saturation.
- Re-run `scripts/load_test.mjs` only on a staging tenant, not during an
  active pilot.
- If latency is isolated to one route, inspect the handler and downstream
  provider/connector.

### rate-limit

- 429 means the tenant plan's rate/burst is exhausted, not an application
  error. Check the tenant plan and recent traffic.
- Do not raise the global limiter to hide a runaway client; identify the
  tenant/actor first.
- For a planned load test, use the enterprise plan and a dedicated test
  tenant.

### inflight

- More than 100 in-flight requests sustained for 5 minutes indicates
  saturation or a slow downstream dependency.
- Check the histogram p99 and database pool metrics.
- Scale the process only after confirming PostgreSQL is not the bottleneck.

### tenant-status

- `eoi_tenant_status_cache_errors_total` increasing means the authoritative
  status query is failing; tenant APIs are failing closed with 403, so check
  PostgreSQL and the `LISTEN` connection first.
- `eoi_tenant_status_cache_entries` dropping to zero repeatedly suggests the
  listener is reconnecting. Check the service log for
  `tenant status listener disconnected`.
- A suspend/resume drill should observe a 403/200 transition across all
  instances within 2.5s. The 2s TTL is the hard staleness bound; normal
  `LISTEN/NOTIFY` propagation is much faster.

## Verification

```powershell
$promtool = ".\tools\observability\prometheus-3.5.0.windows-amd64\promtool.exe"
& $promtool check config .\artifacts\prometheus.rendered.yml
& $promtool check rules .\deploy\observability\alerts.yml
.\tools\observability\alertmanager-0.28.1.windows-amd64\amtool.exe check-config .\deploy\observability\alertmanager.yml
.\scripts\verify_p3b.ps1 -RequireDrill
```

`verify_p3b.ps1` writes `artifacts/p3b_verification.json`. The `alert:drill-delivery`
step requires the local receiver log to contain both `firing` and `resolved`
when `-RequireDrill` is set.
