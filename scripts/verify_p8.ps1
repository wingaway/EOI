param(
  [string]$BaseUrl = "http://127.0.0.1:18100",
  [string]$Token = "config-test-token-0123456789abcdef",
  [string]$Tenant = "clinic",
  [string]$Psql = "D:\Program Files\PostgreSQL\17\bin\psql.exe",
  [string]$OwnerDsn = "postgres://postgres:postgres@127.0.0.1:55432/eoi_core?sslmode=disable",
  [string]$ReleaseVersion = "1.0.1",
  [string]$RunId = (Get-Date -Format "yyyyMMddHHmmss")
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
$Artifacts = Join-Path $Root "artifacts"
New-Item -ItemType Directory -Force -Path $Artifacts | Out-Null
$Steps = @()
$Checks = [ordered]@{}
$ReportPath = Join-Path $Artifacts "p8_verification.json"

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
  $text = if ($Detail -is [string]) { $Detail } else { try { $Detail | ConvertTo-Json -Depth 10 -Compress } catch { "$Detail" } }
  if ($null -eq $text) { $text = "" }
  if ($text.Length -gt 1200) { $text = $text.Substring(0, 1200) + "...[truncated]" }
  $script:Checks[$Name] = [ordered]@{ ok = $Ok; detail = $text }
  if (-not $Ok) { throw "$Name failed: $text" }
  Write-Host "check $Name"
}

function Http([string]$Method, [string]$Path, $Body = $null) {
  $headers = @{ Authorization = "Bearer $Token"; "X-Tenant-ID" = $Tenant }
  if ($null -eq $Body) {
    $response = Invoke-WebRequest -Uri "$BaseUrl$Path" -Method $Method -Headers $headers -UseBasicParsing -SkipHttpErrorCheck -TimeoutSec 30
  } else {
    $headers["Content-Type"] = "application/json"
    $response = Invoke-WebRequest -Uri "$BaseUrl$Path" -Method $Method -Headers $headers -Body ($Body | ConvertTo-Json -Depth 40 -Compress) -UseBasicParsing -SkipHttpErrorCheck -TimeoutSec 30
  }
  $json = $null
  try { $json = $response.Content | ConvertFrom-Json } catch {}
  return [ordered]@{ status = [int]$response.StatusCode; json = $json; content = $response.Content }
}

function Sql([string]$Query) {
  $out = & $Psql $OwnerDsn -t -A -F "|" -c $Query 2>&1
  if ($LASTEXITCODE -ne 0) { throw "psql failed: $out" }
  return ($out -join "`n").Trim()
}

function EnsureRelease() {
  $release = Http "GET" "/v1/tenants/$Tenant/model-releases/$ReleaseVersion"
  if ($release.status -eq 404) {
    $pkg = Get-Content (Join-Path $Root "domainpacks\clinic_pilot.json") -Raw | ConvertFrom-Json
    $pkg.version = $ReleaseVersion
    $created = Http "POST" "/v1/tenants/$Tenant/model-releases" @{ package = $pkg; notes = "P8 verification" }
    Check "model_release_created" ($created.status -eq 201) $created
    $release = Http "GET" "/v1/tenants/$Tenant/model-releases/$ReleaseVersion"
  }
  Check "model_release_found" ($release.status -eq 200) $release
  if ($release.json.status -eq "draft") {
    $published = Http "POST" "/v1/tenants/$Tenant/model-releases/$ReleaseVersion/publish"
    Check "model_release_published" ($published.status -eq 200 -and $published.json.status -eq "published") $published
    $release = Http "GET" "/v1/tenants/$Tenant/model-releases/$ReleaseVersion"
  }
  if ($release.json.status -ne "active") {
    $activated = Http "POST" "/v1/tenants/$Tenant/model-releases/$ReleaseVersion/activate"
    Check "model_release_activated" ($activated.status -eq 200 -and $activated.json.status -eq "active") $activated
  }
  $active = Http "GET" "/v1/tenants/$Tenant/model"
  Check "active_model_version" ($active.status -eq 200 -and $active.json.version -eq $ReleaseVersion) $active
  $sig = Sql "SELECT version || '|' || coalesce(signature->>'key_id','') || '|' || coalesce(length(signature->>'value'),0) FROM eoi_core.model_package WHERE tenant_id='$Tenant' AND version='$ReleaseVersion';"
  Check "model_signature_present" ($sig -like "$ReleaseVersion|*" -and $sig -notlike "*|0") $sig
  return $sig
}

$report = [ordered]@{
  at = (Get-Date).ToString("o")
  ok = $false
  run_id = $RunId
  service_pid = $null
  model_release = $ReleaseVersion
  model_signature = $null
  steps = $Steps
  checks = $Checks
}

try {
  Step "service_health" {
    $health = Http "GET" "/healthz"
    Check "healthz" ($health.status -eq 200 -and $health.json.status -eq "ok") $health
    $report.service_pid = (Get-Content (Join-Path $Artifacts "p6-service.pid") -ErrorAction SilentlyContinue)
  }

  Step "step1_model_runtime" {
    $goodID = "p8-$RunId-good"
    $badID = "p8-$RunId-bad"
    $good = Http "POST" "/v1/tenants/$Tenant/entities" @{
      entity_type = "ClinicVisit"; id = $goodID
      attributes = @{ patient_id = "patient-$RunId"; clinic_id = "clinic-main"; appointment_at = "2026-11-30T16:00:00+08:00"; treatment = "cleaning"; amount = 150000; source_status = "scheduled" }
    }
    Check "good_entity_created" ($good.status -eq 201 -and $good.json.state -eq "scheduled" -and $good.json.model_version -eq $ReleaseVersion) $good
    $bad = Http "POST" "/v1/tenants/$Tenant/entities" @{
      entity_type = "ClinicVisit"; id = $badID
      attributes = @{ patient_id = "patient-$RunId-bad"; clinic_id = "clinic-main"; appointment_at = "2026-11-30T17:00:00+08:00"; treatment = "cleaning"; amount = -5; source_status = "scheduled" }
    }
    Check "bad_entity_created" ($bad.status -eq 201) $bad

    $badGrant = Http "POST" "/v1/tenants/$Tenant/grants" @{
      grant_id = "p8-$RunId-badgrant"; owner_id = "clinic-owner"; owner_kind = "human"
      capability = "clinic.visit"; entity_type = "ClinicVisit"; entity_id = $badID; permission = "clinic.confirm"
      risk = "R1"; max_calls = 1; expires_at = "2026-11-30T18:00:00+08:00"
      scope = @{ resource = "ClinicVisit/$badID"; environment = "business" }; limits = @{ max_calls = 1 }
    }
    Check "bad_grant_issued" ($badGrant.status -eq 201) $badGrant
    $badExec = Http "POST" "/v1/tenants/$Tenant/execute" @{
      request_id = "p8-$RunId-badexec"; grant_id = "p8-$RunId-badgrant"; capability = "clinic.visit"
      entity_type = "ClinicVisit"; entity_id = $badID; command = "ConfirmVisit"
    }
    Check "rule_denies_negative_amount" ($badExec.status -eq 422 -and $badExec.content -match "visit_amount_non_negative") $badExec
  }

  Step "step2_compiler_signature" {
    $report.model_signature = EnsureRelease
  }

  Step "step3_grant_authorization" {
    $goodID = "p8-$RunId-good"
    $noApproval = Http "POST" "/v1/tenants/$Tenant/grants" @{
      grant_id = "p8-$RunId-noapproval"; owner_id = "clinic-owner"; owner_kind = "human"
      capability = "clinic.visit"; entity_type = "ClinicVisit"; entity_id = $goodID; permission = "clinic.confirm"
      risk = "R1"; max_calls = 2; expires_at = "2026-11-30T18:00:00+08:00"
      scope = @{ amount_cents = 150000; data_classes = @("confidential"); environment = "business"; resource = "ClinicVisit/$goodID" }
      limits = @{ max_calls = 2; max_amount_cents = 150000 }
    }
    Check "high_risk_requires_approval" ($noApproval.status -eq 403 -and $noApproval.content -match "approval") $noApproval

    $approval = Http "POST" "/v1/tenants/$Tenant/approvals" @{
      id = "p8-$RunId-approval"; subject = "ClinicVisit/${goodID}:clinic.confirm"; permission = "clinic.confirm"; approver_id = "clinic-approver"; approved = $true
    }
    Check "approval_created" ($approval.status -eq 201 -and $approval.json.approved -eq $true) $approval

    $grant = Http "POST" "/v1/tenants/$Tenant/grants" @{
      grant_id = "p8-$RunId-grant"; owner_id = "clinic-owner"; owner_kind = "human"
      capability = "clinic.visit"; entity_type = "ClinicVisit"; entity_id = $goodID; permission = "clinic.confirm"
      risk = "R1"; max_calls = 2; expires_at = "2026-11-30T18:00:00+08:00"; approval_id = "p8-$RunId-approval"
      scope = @{ amount_cents = 150000; data_classes = @("confidential"); environment = "business"; resource = "ClinicVisit/$goodID" }
      limits = @{ max_calls = 2; max_amount_cents = 150000 }
    }
    Check "grant_signed" ($grant.status -eq 201 -and $grant.json.signature.Length -gt 20 -and $grant.json.issuer_id -eq "config-operator" -and $grant.json.authorizer_id -eq "clinic-approver") $grant

    $exec = Http "POST" "/v1/tenants/$Tenant/execute" @{
      request_id = "p8-$RunId-exec"; requester_id = "config-operator"; grant_id = "p8-$RunId-grant"
      capability = "clinic.visit"; entity_type = "ClinicVisit"; entity_id = $goodID; command = "ConfirmVisit"
      environment = "business"; data_classes = @("confidential"); amount_cents = 150000
    }
    Check "execute_confirmed" ($exec.status -eq 200 -and $exec.json.State -eq "confirmed") $exec
    $script:sessionID = $exec.json.SessionID
    $script:accountability = $exec.json.Accountability
  }

  Step "step4_session_lifecycle" {
    $session = $script:sessionID
    Check "session_created" ([bool]$session) $session
    Check "session_four_roles" ($script:accountability.RequesterID -eq "config-operator" -and $script:accountability.AuthorizerID -eq "clinic-approver" -and $script:accountability.OwnerID -eq "clinic-owner") $script:accountability
    $sess = Sql "SELECT status || '|' || execution_status || '|' || requester_id || '|' || actor_id || '|' || authorizer_id || '|' || owner_id FROM eoi_core.eep_session WHERE tenant_id='$Tenant' AND request_id='p8-$RunId-exec';"
    Check "session_persisted" ($sess -eq "succeeded|success|config-operator|config-operator|clinic-approver|clinic-owner") $sess
    $badSess = Sql "SELECT status || '|' || execution_status || '|' || error_code FROM eoi_core.eep_session WHERE tenant_id='$Tenant' AND request_id='p8-$RunId-badexec';"
    Check "failure_session_recorded" ($badSess -eq "rejected|failure|authorization_denied") $badSess
    $terminal = Http "POST" "/v1/tenants/$Tenant/eep/sessions/$session/transition" @{ action = "cancel"; reason = "p8 terminal guard" }
    Check "terminal_session_rejects_transition" ($terminal.status -eq 409) $terminal
  }

  Step "step5_objective_outcome" {
    $objectiveID = "p8-$RunId-objective"
    $plan = Http "POST" "/v1/tenants/$Tenant/operating/objectives/plan" @{
      id = $objectiveID; name = "P8 verification objective"; owner = "clinic-owner"; metric = "visit_completion"; target = 90; direction = "increase"
    }
    Check "objective_plan_created" ($plan.status -eq 201) $plan
    Check "needs_derived_from_model" ($plan.json.objective.needs.Count -eq 1 -and $plan.json.objective.needs[0].capability -eq "clinic.visit") $plan.json.objective.needs
    Check "model_activities_planned" ($plan.json.activities.Count -eq 1 -and $plan.json.activities[0].tasks.Count -eq 2 -and $plan.json.activities[0].tasks[0].depends_on -contains "task:$objectiveID`:visit_flow:confirm") $plan.json.activities
    $activityID = $plan.json.activities[0].id

    $fact = Http "POST" "/v1/tenants/$Tenant/operating/facts" @{ metric = "visit_completion"; value = 92; unit = "%"; source = "p8-verify"; evidence = "run=$RunId" }
    Check "operating_fact_written" ($fact.status -eq 201 -and $fact.json.value -eq 92) $fact

    $recompute = Http "POST" "/v1/tenants/$Tenant/operating/activities/$activityID/recompute"
    Check "outcome_from_fact" ($recompute.status -eq 200 -and $recompute.json.actual -eq 92 -and $recompute.json.variance -eq 2 -and $recompute.json.goal_met -eq $true) $recompute

    $proposal = Http "POST" "/v1/tenants/$Tenant/operating/activities/$activityID/model-change-proposal"
    Check "model_change_proposed" ($proposal.status -eq 201 -and $proposal.json.recommendation -eq "review_target_and_guardrails") $proposal
    $list = Http "GET" "/v1/tenants/$Tenant/operating/model-change-proposals"
    Check "proposal_listed" ($list.status -eq 200 -and $list.json.proposals.Count -ge 1) $list
  }

  $report.ok = $true
} catch {
  $report.ok = $false
  $report.error = "$_"
  throw
} finally {
  $report.steps = $Steps
  $report | ConvertTo-Json -Depth 12 | Set-Content -Path $ReportPath -Encoding utf8
  Write-Host "report $ReportPath ok=$($report.ok)"
}
