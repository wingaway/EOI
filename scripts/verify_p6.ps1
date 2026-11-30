param(
  [string]$BaseUrl = "http://127.0.0.1:18100",
  [string]$GrafanaUrl = "http://127.0.0.1:3000",
  [string]$Token = "config-test-token-0123456789abcdef",
  [string]$Tenant = "demo",
  [string]$ClinicTenant = "clinic",
  [string]$Psql = "D:\Program Files\PostgreSQL\17\bin\psql.exe",
  [string]$OwnerDsn = "postgres://postgres:postgres@127.0.0.1:55432/eoi_core?sslmode=disable"
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
$Artifacts = Join-Path $Root "artifacts"
New-Item -ItemType Directory -Force -Path $Artifacts | Out-Null
$Steps = @()
$Checks = [ordered]@{}
$ReportPath = Join-Path $Artifacts "p6_verification.json"
$Stamp = Get-Date -Format "yyyyMMddHHmmss"

function Step([string]$Name, [scriptblock]$Action) {
  $sw = [Diagnostics.Stopwatch]::StartNew()
  try {
    & $Action
    $sw.Stop()
    $script:Steps += [ordered]@{ name = $Name; status = "pass"; seconds = [math]::Round($sw.Elapsed.TotalSeconds, 2) }
    Write-Host "[pass] $Name ($([math]::Round($sw.Elapsed.TotalSeconds, 2))s)"
  } catch {
    $sw.Stop()
    $script:Steps += [ordered]@{ name = $Name; status = "fail"; seconds = [math]::Round($sw.Elapsed.TotalSeconds, 2); error = "$_" }
    throw "$Name failed: $_"
  }
}

function Check([string]$Name, [bool]$Ok, $Detail) {
  $text = if ($Detail -is [string]) { $Detail } else { try { $Detail | ConvertTo-Json -Depth 8 -Compress } catch { "$Detail" } }
  if ($null -eq $text) { $text = "" }
  if ($text.Length -gt 1200) { $text = $text.Substring(0, 1200) + "...[truncated]" }
  $script:Checks[$Name] = [ordered]@{ ok = $Ok; detail = $text }
  if (-not $Ok) { throw "$Name failed: $text" }
  Write-Host "check $Name"
}

function Http([string]$Method, [string]$Path, $Body = $null, [string]$AsTenant = $Tenant) {
  $headers = @{ Authorization = "Bearer $Token"; "X-Tenant-ID" = $AsTenant }
  $uri = "$BaseUrl$Path"
  if ($null -eq $Body) {
    $response = Invoke-WebRequest -Uri $uri -Method $Method -Headers $headers -UseBasicParsing -SkipHttpErrorCheck
  } else {
    $headers["Content-Type"] = "application/json"
    $response = Invoke-WebRequest -Uri $uri -Method $Method -Headers $headers -Body ($Body | ConvertTo-Json -Depth 20 -Compress) -UseBasicParsing -SkipHttpErrorCheck
  }
  $json = $null
  try { $json = $response.Content | ConvertFrom-Json } catch {}
  return [ordered]@{ status = [int]$response.StatusCode; json = $json; content = $response.Content }
}

function Sql([string]$Query) {
  $out = & $Psql $OwnerDsn -t -A -c $Query 2>&1
  if ($LASTEXITCODE -ne 0) { throw "psql failed: $out" }
  return ($out -join "`n").Trim()
}

$report = [ordered]@{
  at = (Get-Date).ToString("o")
  ok = $false
  audit = @("M1", "M2", "M3", "M4", "M5", "M9", "M10", "D2")
  service_pid = $null
  grafana_pid = $null
  steps = $Steps
  checks = $Checks
}

try {
  $pidFile = Join-Path $Artifacts "p6-service.pid"
  if (Test-Path $pidFile) { $report.service_pid = [int](Get-Content $pidFile -Raw) }
  $grafanaPidFile = Join-Path $Artifacts "grafana.pid"
  if (Test-Path $grafanaPidFile) { $report.grafana_pid = [int](Get-Content $grafanaPidFile -Raw) }

  Step "service_health" {
    $h = Http "GET" "/healthz"
    Check "health_ok" ($h.status -eq 200 -and $h.json.status -eq "ok") $h.json
    if ($report.service_pid) {
      Check "service_process_alive" ($null -ne (Get-Process -Id $report.service_pid -ErrorAction SilentlyContinue)) $report.service_pid
    }
  }

  Step "m1_d2_plan_execution_split" {
    $cols = Sql "SELECT count(*) FROM information_schema.columns WHERE table_schema='eoi_core' AND table_name='operating_task' AND column_name IN ('assignee','provider_id','provider_kind','outcome','attempts');"
    Check "task_has_no_execution_columns" ($cols -eq "0") "execution_columns=$cols"
    $patchStatus = Http "PATCH" "/v1/tenants/$Tenant/operating/tasks/task-b" @{ status = "assigned" }
    Check "patch_rejects_assigned" ($patchStatus.status -eq 400) $patchStatus.content
    $patchExec = Http "PATCH" "/v1/tenants/$Tenant/operating/tasks/task-b" @{ status = "completed"; outcome = "x" }
    Check "patch_rejects_execution_field" ($patchExec.status -eq 400) $patchExec.content
    $exec = Sql "SELECT count(*) FROM eoi_core.operating_execution WHERE tenant_id='$Tenant' AND execution_id='execution:task-b:1' AND status='failed' AND finished_at IS NOT NULL;"
    Check "dispatch_wrote_execution" ($exec -eq "1") "execution_rows=$exec"
    $link = Sql "SELECT count(*) FROM eoi_core.provider_job p JOIN eoi_core.operating_execution e ON e.tenant_id=p.tenant_id AND e.execution_id=p.execution_id WHERE p.tenant_id='$Tenant' AND p.job_id='job-d7828c3ce935f9a491e94cf6f984a089' AND p.session_id='operating:'||e.execution_id;"
    Check "provider_job_links_execution" ($link -eq "1") "linked_jobs=$link"
  }

  Step "m2_adapter_in_pg_execute" {
    $ev = Sql "SELECT count(*) FROM eoi_core.eep_evidence WHERE evidence_id='evidence:p6-m2-exec:adapter' AND kind='adapter_result' AND session_id='session:${ClinicTenant}:p6-m2-exec';"
    Check "adapter_evidence_persisted" ($ev -eq "1") "evidence_rows=$ev"
    $state = Sql "SELECT state FROM eoi_core.entity_instance WHERE tenant_id='$ClinicTenant' AND type_name='ClinicVisit' AND instance_id='V-1019';"
    Check "adapter_state_mutated" ($state -eq "confirmed") "state=$state"
    $events = Sql "SELECT count(*) FROM eoi_core.eep_event WHERE tenant_id='$ClinicTenant';"
    Check "adapter_event_emitted" ([int]$events -ge 4) "eep_events=$events"
  }

  Step "m3_worker_unknown_execution" {
    $unknown = Sql "SELECT count(*) FROM eoi_core.eep_unknown_result WHERE tenant_id='$Tenant' AND unknown_id='unknown:task:task-b:1' AND status='open' AND session_id='operating:execution:task-b:1' AND request_id='task:task-b:1';"
    Check "terminal_failure_enqueued_unknown" ($unknown -eq "1") "unknown_rows=$unknown"
    $job = Sql "SELECT status FROM eoi_core.provider_job WHERE tenant_id='$Tenant' AND job_id='job-d7828c3ce935f9a491e94cf6f984a089';"
    Check "job_dead_lettered" ($job -eq "dead_letter") "job_status=$job"
    $exec = Sql "SELECT count(*) FROM eoi_core.operating_execution WHERE tenant_id='$Tenant' AND execution_id='execution:task-b:1' AND status='failed' AND outcome LIKE '%refused%';"
    Check "execution_failed_with_outcome" ($exec -eq "1") "execution_rows=$exec"
  }

  Step "m4_contract_and_binding" {
    $defs = Http "GET" "/v1/tenants/$Tenant/capabilities/definitions"
    $def = @($defs.json.definitions | Where-Object { $_.id -eq "p6.contract.test" })
    Check "contract_definition_present" ($defs.status -eq 200 -and $def.Count -eq 1) $defs.status
    Check "contract_has_evidence" (@($def[0].contract.evidence_schema).Count -eq 1 -and $def[0].contract.evidence_schema[0].id -eq "receipt") $def[0].contract.evidence_schema
    Check "contract_has_cost" ($def[0].contract.cost.currency -eq "CNY" -and $def[0].contract.cost.per_call -eq 5) $def[0].contract.cost
    Check "contract_has_quality" ($def[0].contract.quality.min_success_rate -eq 0.95 -and $def[0].contract.quality.max_p95_latency_ms -eq 800) $def[0].contract.quality
    $portfolio = Http "GET" "/v1/tenants/$Tenant/capabilities/portfolio"
    $binding = @($portfolio.json.bindings | Where-Object { $_.capability -eq "p6.contract.test" })
    Check "binding_selected_with_reason" ($binding.Count -eq 1 -and $binding[0].reason -match "selected quality=90") $binding[0].reason
    Check "binding_has_contract_version" ($binding[0].contract_version -eq "1.0.0") $binding[0].contract_version
    Check "binding_has_expiry" ($null -ne $binding[0].expires_at -and $binding[0].expires_at -ne "") $binding[0].expires_at
    $persisted = Http "GET" "/v1/tenants/$Tenant/capabilities/bindings"
    $persistedBinding = @($persisted.json.bindings | Where-Object { $_.capability -eq "p6.contract.test" })
    Check "binding_persisted_api" ($persisted.status -eq 200 -and $persistedBinding.Count -eq 1 -and $persistedBinding[0].reason -match "selected quality=90") $persisted.status
    $bindingRows = Sql "SELECT count(*) FROM eoi_core.capability_binding WHERE tenant_id='$Tenant' AND capability_id='p6.contract.test' AND contract_version='1.0.0' AND selected IS NOT NULL;"
    Check "binding_persisted_db" ($bindingRows -eq "1") "binding_rows=$bindingRows"
  }

  Step "m5_eventlog_and_role_schema" {
    $rs = Http "GET" "/v1/tenants/$Tenant/experience/role-schemas"
    $row = @($rs.json.role_schemas | Where-Object { $_.entity_type -eq "SalesOrder" -and $_.role -eq "finance" })
    Check "role_schema_persisted" ($rs.status -eq 200 -and $row.Count -eq 1) $rs.status
    Check "role_schema_hides_customer" ($row[0].hidden_fields -contains "customer_id" -and $row[0].actions -contains "ConfirmOrder") $row[0]
    $seq = Sql "SELECT count(*) FROM eoi_core.data_change_event WHERE tenant_id='$Tenant' AND event_id='p6-event-1' AND contract_id='party.v1' AND sequence=1;"
    Check "data_event_sequence_persisted" ($seq -eq "1") "event_rows=$seq"
    $events = Http "GET" "/v1/tenants/$Tenant/data/events?contract=party.v1"
    Check "data_event_api_reads_db" ($events.status -eq 200 -and @($events.json.events).Count -ge 1) $events.status
  }

  Step "m9_scim_and_billing" {
    $users = Http "GET" "/v1/tenants/$Tenant/scim/v2/Users`?filter=userName%20eq%20%22scim-test@example.com%22"
    Check "scim_user_filter" ($users.status -eq 200 -and $users.json.totalResults -eq 1 -and $users.json.Resources[0].userName -eq "scim-test@example.com") $users.json.totalResults
    $group = Sql "SELECT count(*) FROM eoi_core.scim_group WHERE tenant_id='$Tenant' AND group_id='scim-group-1' AND name='P6 Finance';"
    Check "scim_group_persisted" ($group -eq "1") "group_rows=$group"
    $inactive = Http "GET" "/v1/tenants/$Tenant/scim/v2/Users`?filter=userName%20eq%20%22scim-delete@example.com%22"
    Check "scim_deactivate_sets_active_false" ($inactive.status -eq 200 -and $inactive.json.totalResults -eq 1 -and $inactive.json.Resources[0].active -eq $false) $inactive.json.Resources[0].active
  }

  Step "m10_grafana_and_oncall_relay" {
    if ($report.grafana_pid) {
      Check "grafana_process_alive" ($null -ne (Get-Process -Id $report.grafana_pid -ErrorAction SilentlyContinue)) $report.grafana_pid
    }
    $health = Invoke-RestMethod "$GrafanaUrl/api/health" -TimeoutSec 10
    Check "grafana_health" ($health.database -eq "ok" -and $health.version -eq "12.4.2") $health
    $dash = Invoke-RestMethod "$GrafanaUrl/api/search?type=dash-db" -TimeoutSec 10
    $dashRow = @($dash | Where-Object { $_.uid -eq "eoi-core-slo" })
    Check "grafana_dashboard_provisioned" ($dashRow.Count -eq 1 -and $dashRow[0].title -eq "EOI Core · SLO") $dashRow[0].title
    $query = Invoke-RestMethod "$GrafanaUrl/api/datasources/proxy/uid/eoi-prometheus/api/v1/query?query=sum(rate(eoi_http_requests_total[5m]))" -TimeoutSec 10
    Check "grafana_prometheus_query" ($query.status -eq "success" -and @($query.data.result).Count -ge 1) $query.status
    $amConfig = Get-Content (Join-Path $Root "deploy\observability\alertmanager.yml") -Raw
    Check "alertmanager_targets_relay" ($amConfig -match "127.0.0.1:18100/alerts/relay") "alertmanager config"
    $probe = "P6Verify-$Stamp"
    $alert = @{ receiver = "eoi-oncall"; status = "firing"; alerts = @(@{ status = "firing"; labels = @{ alertname = $probe; severity = "warning" }; annotations = @{ summary = "p6 verify relay" } }) }
    $relay = Http "POST" "/alerts/relay" $alert
    Check "relay_accepts_alert" ($relay.status -eq 202 -and $relay.json.status -eq "journaled") $relay.content
    $journal = Join-Path $Artifacts "oncall-relay.jsonl"
    $tail = if (Test-Path $journal) { (Get-Content $journal -Tail 5) -join "`n" } else { "" }
    Check "relay_journaled_alert" ($tail -match $probe) $probe
  }

  $report.ok = $true
  $report.steps = $Steps
  $report | ConvertTo-Json -Depth 20 | Set-Content $ReportPath -Encoding utf8
  [ordered]@{ ok = $true; steps = @($Steps).Count; checks = $Checks.Count; report = $ReportPath } | ConvertTo-Json -Compress
  Write-Output "verification report: $ReportPath"
} catch {
  $report.error = "$_"
  $report | ConvertTo-Json -Depth 20 | Set-Content $ReportPath -Encoding utf8
  throw
}
