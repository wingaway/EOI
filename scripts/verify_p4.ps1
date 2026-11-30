param(
  [string]$BaseUrl = "http://127.0.0.1:18100",
  [string]$Token = "config-test-token-0123456789abcdef",
  [string]$Tenant = "demo",
  [switch]$SkipBuild,
  [switch]$SkipGoTests
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
$Artifacts = Join-Path $Root "artifacts"
New-Item -ItemType Directory -Force -Path $Artifacts | Out-Null
$Stamp = Get-Date -Format "yyyyMMdd_HHmmss"
$Steps = @()
$Checks = [ordered]@{}
$ReportPath = Join-Path $Artifacts "p4_verification.json"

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
  $script:Checks[$Name] = [ordered]@{ ok = $Ok; detail = $Detail }
  if (-not $Ok) { throw "$Name failed: $($Detail | ConvertTo-Json -Depth 20 -Compress)" }
  Write-Host "check $Name"
}

function Http([string]$Method, [string]$Path, $Body = $null) {
  $headers = @{ Authorization = "Bearer $Token"; "X-Tenant-ID" = $Tenant }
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

$report = [ordered]@{
  at = (Get-Date).ToString("o")
  ok = $false
  batches = @("P4-A", "P4-B", "P4-C", "P4-D", "P4-E")
  steps = $Steps
  checks = $Checks
}

try {
  if (-not $SkipBuild) {
    Step "build" {
      Push-Location $Root
      try {
        go build ./...
        if ($LASTEXITCODE -ne 0) { throw "go build failed" }
        go build -o (Join-Path $Root "bin\eoi-core-full.exe") ./cmd/eoi-core
        if ($LASTEXITCODE -ne 0) { throw "binary build failed" }
      } finally { Pop-Location }
    }
  }
  if (-not $SkipGoTests) {
    Step "go_tests_p4" {
      Push-Location $Root
      try {
        go test -count=1 ./internal/kernel ./internal/model ./internal/operating ./internal/eep ./internal/capability ./internal/data ./internal/experience ./internal/auditarchive ./internal/governance ./internal/api ./internal/pg
        if ($LASTEXITCODE -ne 0) { throw "P4 go tests failed" }
      } finally { Pop-Location }
    }
  }

  Step "p4a_validate_domainpacks" {
    Push-Location $Root
    try {
      $output = & (Join-Path $Root "bin\eoi-core-full.exe") validate -packs domainpacks 2>&1
      if ($LASTEXITCODE -ne 0) { throw "validate failed: $output" }
      $lines = @($output | Where-Object { $_ -match "^\S+ \S+ \S+" })
      Check "domainpacks_validated" ($lines.Count -ge 4) $lines
    } finally { Pop-Location }
  }

  Step "p4b_objective_plan" {
    $id = "verify-grow-$Stamp"
    $plan = Http "POST" "/v1/tenants/$Tenant/operating/objectives/plan" ([ordered]@{
      id = $id; name = "Verify growth"; owner = "ops"; metric = "revenue"; target = 1000; direction = "increase";
      needs = @(
        [ordered]@{ capability = "sales.confirm"; priority = 2 },
        [ordered]@{ capability = "sales.fulfill"; depends_on = @("sales.confirm"); priority = 1 }
      )
    })
    Check "objective_plan_status" ($plan.status -eq 201) $plan.status
    Check "objective_plan_tasks" ($plan.json.activity.tasks.Count -eq 2) $plan.json.activity
    $actual = Http "POST" "/v1/tenants/$Tenant/operating/activities/activity:$id/actual" @{ actual = 1200 }
    Check "objective_actual_status" ($actual.status -eq 200) $actual.status
    Check "objective_goal_met" ($actual.json.goal_met -eq $true -and $actual.json.variance -eq 200) $actual.json
  }

  Step "p4c_eep_session_and_unknown" {
    $entity = "verify-p4c-$Stamp"
    $grant = "verify-p4c-grant-$Stamp"
    $request = "verify-p4c-exec-$Stamp"
    $created = Http "POST" "/v1/tenants/$Tenant/entities" @{ entity_type = "SalesOrder"; id = $entity; attributes = @{ customer_id = "c1"; amount = 10 } }
    Check "p4c_entity_status" ($created.status -eq 201) $created.status
    $issued = Http "POST" "/v1/tenants/$Tenant/grants" @{
      grant_id = $grant; owner_id = "owner-1"; owner_kind = "human"; capability = "sales.confirm";
      entity_type = "SalesOrder"; entity_id = $entity; permission = "sales_order.confirm"; max_calls = 1
    }
    Check "p4c_grant_status" ($issued.status -eq 201) $issued.status
    $exec = Http "POST" "/v1/tenants/$Tenant/execute" @{
      request_id = $request; grant_id = $grant; capability = "sales.confirm";
      entity_type = "SalesOrder"; entity_id = $entity; command = "ConfirmOrder"
    }
    Check "p4c_execute_status" ($exec.status -eq 200) $exec.status
    $sessionID = $exec.json.session_id
    if (-not $sessionID) { $sessionID = $exec.json.SessionID }
    Check "p4c_session_id" (-not [string]::IsNullOrWhiteSpace($sessionID)) $sessionID
    $session = Http "GET" "/v1/tenants/$Tenant/eep/sessions/$sessionID"
    Check "p4c_session_status" ($session.status -eq 200 -and $session.json.status -eq "succeeded") $session.status
    Check "p4c_events_and_evidence" ($session.json.events.Count -eq 4 -and $session.json.evidence.Count -ge 1) @{ events = @($session.json.events).Count; evidence = @($session.json.evidence).Count }
    $unknown = Http "POST" "/v1/tenants/$Tenant/eep/unknown-results" @{ session_id = $sessionID; request_id = $request; payload = '{"reason":"provider timeout"}' }
    Check "p4c_unknown_status" ($unknown.status -eq 202) $unknown.status
    $list = Http "GET" "/v1/tenants/$Tenant/eep/unknown-results"
    $open = @($list.json.unknown_results | Where-Object { $_.request_id -eq $request })
    Check "p4c_unknown_open" ($open.Count -eq 1) $list.json.unknown_results
    $resolve = Http "POST" "/v1/tenants/$Tenant/eep/unknown-results/$($open[0].id)/resolve" @{ status = "resolved" }
    Check "p4c_unknown_resolve" ($resolve.status -eq 200) $resolve.status
  }

  Step "p4d_capability_contract" {
    $contract = [ordered]@{
      id = "sales.confirm.contract"; capability = "sales.confirm"; version = "9.0.0";
      input_schema = @{ order_id = @{ required = $true } }; output_schema = @{ state = @{ type = "string" } };
      latency_ms = 200; availability = 0.99; max_retries = 2; backward_compatible = $true
    }
    $put = Http "POST" "/v1/tenants/$Tenant/capabilities/definitions" ([ordered]@{
      id = "sales.confirm"; name = "Order Confirmation"; category = "sales"; description = "Confirm sales orders";
      risk = "R1"; environments = @("business"); target_level = 4; contract = $contract
    })
    Check "p4d_contract_put" ($put.status -eq 201 -and $put.json.contract.version -eq "9.0.0") $put.status
    $defs = Http "GET" "/v1/tenants/$Tenant/capabilities/definitions"
    $live = @($defs.json.definitions | Where-Object { $_.id -eq "sales.confirm" -and $_.contract.id -eq "sales.confirm.contract" })
    Check "p4d_contract_persisted" ($live.Count -eq 1) $live
    $breaking = [ordered]@{
      id = "sales.confirm.contract"; capability = "sales.confirm"; version = "9.0.1";
      input_schema = @{}; output_schema = @{ state = @{ type = "string" } };
      latency_ms = 200; availability = 0.99; max_retries = 2; backward_compatible = $true
    }
    $bad = Http "POST" "/v1/tenants/$Tenant/capabilities/definitions" ([ordered]@{
      id = "sales.confirm"; name = "Order Confirmation"; category = "sales"; description = "Confirm sales orders";
      risk = "R1"; environments = @("business"); target_level = 4; contract = $breaking
    })
    Check "p4d_breaking_rejected" ($bad.status -eq 400) $bad.status
  }

  Step "p4e_data_events" {
    $eventID = "verify-event-$Stamp"
    $append = Http "POST" "/v1/tenants/$Tenant/data/events" @{
      id = $eventID; contract_id = "sales_order"; operation = "upsert"; payload = @{ id = "1"; amount = 10 }; source = "verify"
    }
    Check "p4e_event_append" ($append.status -eq 202) $append.status
    $replay = Http "GET" "/v1/tenants/$Tenant/data/events/replay?contract=sales_order"
    Check "p4e_event_replay" ($replay.status -eq 200 -and @($replay.json.replay).Count -ge 1) @($replay.json.replay).Count
  }

  Step "p4e_audit_archive_job" {
    $job = Http "POST" "/v1/tenants/$Tenant/audit/exports" @{ format = "json" }
    Check "archive_job_accepted" ($job.status -eq 202 -and $job.json.id) $job.status
    $done = $null
    for ($i = 0; $i -lt 20; $i++) {
      $done = Http "GET" "/v1/tenants/$Tenant/audit/exports/$($job.json.id)"
      if ($done.json.status -eq "succeeded") { break }
      Start-Sleep -Milliseconds 100
    }
    Check "archive_job_succeeded" ($done.json.status -eq "succeeded" -and $done.json.artifact.worm_locked -eq $true -and $done.json.artifact.sha256) $done.json
  }

  $report.ok = $true
  $report.steps = $Steps
  $report | ConvertTo-Json -Depth 8 | Set-Content $ReportPath -Encoding utf8
  $report | ConvertTo-Json -Depth 8
  Write-Output "verification report: $ReportPath"
} catch {
  $report.error = "$_"
  $report | ConvertTo-Json -Depth 8 | Set-Content $ReportPath -Encoding utf8
  throw
}
