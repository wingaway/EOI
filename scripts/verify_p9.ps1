param(
  [string]$BaseUrl = "http://127.0.0.1:18100",
  [string]$Token = "config-test-token-0123456789abcdef",
  [string]$Tenant = "clinic",
  [string]$Psql = "D:\Program Files\PostgreSQL\17\bin\psql.exe",
  [string]$OwnerDsn = "postgres://postgres:postgres@127.0.0.1:55432/eoi_core?sslmode=disable",
  [string]$RunId = (Get-Date -Format "yyyyMMddHHmmss"),
  [string]$OnlyStep = ""
)
$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
$Artifacts = Join-Path $Root "artifacts"
New-Item -ItemType Directory -Force -Path $Artifacts | Out-Null
$Steps = @()
$Checks = [ordered]@{}
$ReportPath = Join-Path $Artifacts "p9_verification.json"
$StartedAt = (Get-Date).ToString("o")
$DefaultTenant = $Tenant
$Expires = (Get-Date).ToUniversalTime().AddHours(1).ToString("o")
$Prefix = "p9-$RunId"

function Step([string]$Name, [scriptblock]$Action) {
  if ($OnlyStep -ne "" -and $Name -notlike "*$OnlyStep*") {
    Write-Host "[skip] $Name"
    return
  }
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
  if ($Detail -is [string]) {
    $text = $Detail
  } elseif ($Detail -is [System.Collections.IDictionary] -and $Detail.Contains("status") -and $Detail.Contains("content")) {
    $text = "http_status=$($Detail["status"]); body=$($Detail["content"])"
  } else {
    try { $text = $Detail | ConvertTo-Json -Depth 8 -Compress } catch { $text = "$Detail" }
  }
  if ($null -eq $text) { $text = "" }
  if ($text.Length -gt 1500) { $text = $text.Substring(0, 1500) + "...[truncated]" }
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
  $out = & $Psql $OwnerDsn -t -A -q -F "|" -c $Query 2>&1
  if ($LASTEXITCODE -ne 0) { throw "psql failed: $out" }
  return ($out -join "`n").Trim()
}
function WaitFor([scriptblock]$Probe, [int]$Seconds = 20, [string]$Label = "condition") {
   $deadline = (Get-Date).AddSeconds($Seconds)
   do {
     $value = & $Probe
     if ($value) { return $value }
     Start-Sleep -Milliseconds 500
   } while ((Get-Date) -lt $deadline)
   throw "timed out waiting for $Label"
}
function NewVisit([string]$ID, [int]$Amount = 100000, [string]$Appointment = "2026-11-30T18:00:00+08:00") {
  $r = Http "POST" "/v1/tenants/$Tenant/entities" @{
    entity_type = "ClinicVisit"; id = $ID
    attributes = @{ patient_id = "patient-$ID"; clinic_id = "clinic-main"; appointment_at = $Appointment; treatment = "cleaning"; amount = $Amount; source_status = "scheduled" }
  }
  Check "entity_$ID" ($r.status -eq 201 -and $r.json.state -eq "scheduled") $r
  return $r
}
function NewApproval([string]$ID, [string]$Subject, [string]$Approver) {
  $r = Http "POST" "/v1/tenants/$Tenant/approvals" @{ id = $ID; subject = $Subject; permission = "clinic.confirm"; approver_id = $Approver; approved = $true }
  Check "approval_$ID" ($r.status -eq 201 -and $r.json.approved -eq $true) $r
  return $r
}
function NewGrant([string]$ID, [string]$EntityID, $ApprovalIDs, [int]$Required, [int]$MaxCalls = 1, [int]$MaxTotal = 150000, [string]$DelegatedFrom = "", [string]$Owner = "clinic-owner", [string]$Issuer = "config-operator") {
  $grantExpires = if ($DelegatedFrom -ne "") { (Get-Date).ToUniversalTime().AddMinutes(30).ToString("o") } else { $Expires }
  $body = @{
    grant_id = $ID; owner_id = $Owner; owner_kind = "human"; actor_id = "config-operator"; actor_kind = "human"
    issuer_id = $Issuer; capability = "clinic.visit"; entity_type = "ClinicVisit"; entity_id = $EntityID
    permission = "clinic.confirm"; risk = "R1"; max_calls = $MaxCalls; expires_at = $grantExpires
    approval_ids = $ApprovalIDs; required_approvals = $Required
    scope = @{ amount_cents = $MaxTotal; data_classes = @("confidential"); environment = "business"; resource = "ClinicVisit/$EntityID" }
    limits = @{ max_calls = $MaxCalls; max_amount_cents = 100000; max_total_amount_cents = $MaxTotal }
  }
  if ($DelegatedFrom -ne "") { $body.delegated_from = $DelegatedFrom }
  return Http "POST" "/v1/tenants/$Tenant/grants" $body
}
function ExecuteVisit([string]$RequestID, [string]$GrantID, [string]$EntityID, [int]$Amount = 100000, [string]$OrgNodeID = "") {
  $body = @{ request_id = $RequestID; requester_id = "config-operator"; grant_id = $GrantID; capability = "clinic.visit"; entity_type = "ClinicVisit"; entity_id = $EntityID; command = "ConfirmVisit"; environment = "business"; data_classes = @("confidential"); amount_cents = $Amount }
  if ($OrgNodeID -ne "") { $body.org_node_id = $OrgNodeID }
  return Http "POST" "/v1/tenants/$Tenant/execute" $body
}
function ResetVisitState([string]$EntityID) {
  $n = Sql "UPDATE eoi_core.entity_instance SET state='scheduled', updated_at=now() WHERE tenant_id='$Tenant' AND type_name='ClinicVisit' AND instance_id='$EntityID' RETURNING 1;"
  if ($n -ne "1") { throw "failed to reset entity $EntityID" }
}

$report = [ordered]@{
  at = (Get-Date).ToString("o"); ok = $false; run_id = $RunId; service_pid = $null
  tenant = $Tenant; steps = $Steps; checks = $Checks
}
try {
  Step "step1_signature_and_erl" {
    $health = Http "GET" "/healthz"
    Check "healthz" ($health.status -eq 200 -and $health.json.status -eq "ok") $health
    $report.service_pid = (Get-Content (Join-Path $Artifacts "p6-service.pid") -ErrorAction SilentlyContinue)
    $sig = Sql "SELECT version || '|' || coalesce(signature->>'key_id','') || '|' || coalesce(length(signature->>'value'),0) FROM eoi_core.model_package WHERE tenant_id='$Tenant' AND version='1.0.1';"
    Check "clinic_active_model_signed" ($sig -like "1.0.1|local-model-key-1|*" -and $sig -notlike "*|0") $sig
    $demoSig = Sql "SELECT version || '|' || coalesce(signature->>'key_id','') || '|' || coalesce(length(signature->>'value'),0) FROM eoi_core.model_package WHERE tenant_id='demo' AND version='1.2.1';"
    Check "demo_active_model_signed" ($demoSig -like "1.2.1|local-model-key-1|*" -and $demoSig -notlike "*|0") $demoSig
    # Temporarily mark the legacy unsigned release publishable, then prove the
    # activation path rejects it before touching active_model.
    Sql "UPDATE eoi_core.model_package SET release_status='published' WHERE tenant_id='$Tenant' AND version='1.0.0';" | Out-Null
    try {
      $unsignedActivate = Http "POST" "/v1/tenants/$Tenant/model-releases/1.0.0/activate"
    } finally {
      Sql "UPDATE eoi_core.model_package SET release_status='previous' WHERE tenant_id='$Tenant' AND version='1.0.0';" | Out-Null
    }
    Check "strict_signature_rejects_unsigned_release" ($unsignedActivate.status -eq 403 -and $unsignedActivate.content -match "unsigned|signature") $unsignedActivate
    $active = Http "GET" "/v1/tenants/$Tenant/model"
    Check "strict_signature_keeps_signed_active" ($active.status -eq 200 -and $active.json.version -eq "1.0.1") $active
    Push-Location $Root
    try { $erl = & go test ./internal/erl -run 'Test' -count=1 2>&1; $erlCode = $LASTEXITCODE } finally { Pop-Location }
    Check "erl_functions_and_validation_tests" ($erlCode -eq 0) ($erl -join "`n")
  }

  Step "step2_grant_multi_approval" {
    $entity = "$Prefix-multi"
    NewVisit $entity 100000 "2026-11-30T19:00:00+08:00"
    $subject = "ClinicVisit/${entity}:clinic.confirm"
    $a1 = "$Prefix-approval-1"; $a2 = "$Prefix-approval-2"
    NewApproval $a1 $subject "clinic-approver-a" | Out-Null
    NewApproval $a2 $subject "clinic-approver-b" | Out-Null
    $insufficient = NewGrant "$Prefix-grant-insufficient" $entity @($a1) 2
    Check "multi_approval_rejects_short_set" ($insufficient.status -eq 403 -and $insufficient.content -match "approvals required") $insufficient
    $grant = NewGrant "$Prefix-grant-multi" $entity @($a1,$a2) 2
    Check "multi_approval_grant_issued" ($grant.status -eq 201 -and $grant.json.required_approvals -eq 2 -and $grant.json.approval_ids.Count -eq 2 -and $grant.json.signature.Length -gt 20) $grant
    Check "multi_approval_authorizer_distinct" ($grant.json.authorizer_id -ne "" -and $grant.json.authorizer_id -ne "config-operator" -and $grant.json.authorizer_id -ne "clinic-owner") $grant.json
    $exec = ExecuteVisit "$Prefix-exec-multi" "$Prefix-grant-multi" $entity 100000
    Check "multi_approval_execute" ($exec.status -eq 200 -and $exec.json.State -eq "confirmed") $exec
    $stored = Sql "SELECT jsonb_array_length(approval_ids) || '|' || required_approvals || '|' || coalesce(authorizer_id,'') FROM eoi_core.grant_record WHERE tenant_id='$Tenant' AND grant_id='$Prefix-grant-multi';"
    Check "multi_approval_persisted" ($stored -like "2|2|*") $stored
    $script:multiEntity = $entity
  }

  Step "step3_automatic_fact" {
    $metric = "p9_auto_$RunId"
    $binding = Http "POST" "/v1/tenants/$Tenant/operating/metric-bindings" @{
      metric = $metric; event_type = "ClinicVisit.ConfirmVisit"; aggregation = "count"; enabled = $true
    }
    Check "metric_binding_written" ($binding.status -eq 201 -and $binding.json.metric -eq $metric -and $binding.json.enabled -eq $true) $binding
    $entity = "$Prefix-autofact"
    NewVisit $entity 100000 "2026-11-30T19:10:00+08:00"
    $approval = "$Prefix-approval-auto"
    NewApproval $approval "ClinicVisit/${entity}:clinic.confirm" "clinic-approver-a" | Out-Null
    $grant = NewGrant "$Prefix-grant-auto" $entity @($approval) 1
    Check "auto_grant_issued" ($grant.status -eq 201) $grant
    $exec = ExecuteVisit "$Prefix-exec-auto" "$Prefix-grant-auto" $entity 100000
    Check "auto_fact_execute" ($exec.status -eq 200 -and $exec.json.State -eq "confirmed") $exec
    $fact = Sql "SELECT value || '|' || source || '|' || coalesce(automatic::text,'') || '|' || coalesce(event_id,'') FROM eoi_core.operating_fact WHERE tenant_id='$Tenant' AND metric_id='$metric' ORDER BY recorded_at DESC LIMIT 1;"
    Check "automatic_fact_from_runtime" ($fact -eq "1|runtime|true|$Prefix-exec-auto") $fact
    $dup = Sql "SELECT count(*) FROM eoi_core.operating_fact WHERE tenant_id='$Tenant' AND metric_id='$metric';"
    Check "automatic_fact_deduplicated" ($dup -eq "1") $dup
  }

  Step "step4_grant_delegation_cumulative" {
    $entity = "$Prefix-delegated"
    NewVisit $entity 100000 "2026-11-30T19:20:00+08:00"
    $approval = "$Prefix-approval-delegated"
    NewApproval $approval "ClinicVisit/${entity}:clinic.confirm" "clinic-approver-a" | Out-Null
    $parent = NewGrant "$Prefix-grant-parent" $entity @($approval) 1 3 250000
    Check "delegation_parent_issued" ($parent.status -eq 201) $parent
    $child = NewGrant "$Prefix-grant-child" $entity @($approval) 1 3 250000 "$Prefix-grant-parent" "child-owner" "config-operator"
    Check "delegation_child_issued" ($child.status -eq 201 -and $child.json.delegated_from -eq "$Prefix-grant-parent") $child
    $badChain = NewGrant "$Prefix-grant-badchain" $entity @($approval) 1 1 250000 "$Prefix-grant-parent" "other-owner" "malicious-issuer"
    Check "delegation_rejects_foreign_issuer" ($badChain.status -eq 403 -and $badChain.content -match "issuer") $badChain
    $e1 = ExecuteVisit "$Prefix-exec-del-1" "$Prefix-grant-child" $entity 100000
    Check "delegation_execute_1" ($e1.status -eq 200 -and $e1.json.State -eq "confirmed") $e1
    ResetVisitState $entity
    $e2 = ExecuteVisit "$Prefix-exec-del-2" "$Prefix-grant-child" $entity 100000
    Check "delegation_execute_2" ($e2.status -eq 200 -and $e2.json.State -eq "confirmed") $e2
    ResetVisitState $entity
    $e3 = ExecuteVisit "$Prefix-exec-del-3" "$Prefix-grant-child" $entity 100000
    Check "delegation_cumulative_limit" ($e3.status -eq 403 -and $e3.content -match "cumulative|max_total_amount_cents") $e3
    $counters = Sql "SELECT (SELECT used || '|' || used_amount_cents FROM eoi_core.grant_record WHERE tenant_id='$Tenant' AND grant_id='$Prefix-grant-child') || '||' || (SELECT used || '|' || used_amount_cents FROM eoi_core.grant_record WHERE tenant_id='$Tenant' AND grant_id='$Prefix-grant-parent');"
    Check "delegation_parent_child_counters" ($counters -eq "2|200000||2|200000") $counters
  }

  Step "step5_async_session" {
    $entity = "$Prefix-async"
    NewVisit $entity 100000 "2026-11-30T19:30:00+08:00"
    $approval = "$Prefix-approval-async"
    NewApproval $approval "ClinicVisit/${entity}:clinic.confirm" "clinic-approver-a" | Out-Null
    $grant = NewGrant "$Prefix-grant-async" $entity @($approval) 1
    Check "async_grant_issued" ($grant.status -eq 201) $grant
    $requestID = "$Prefix-async-ok"
    $submit = Http "POST" "/v1/tenants/$Tenant/eep/async" @{
      request_id = $requestID; requester_id = "config-operator"; grant_id = "$Prefix-grant-async"; capability = "clinic.visit"; entity_type = "ClinicVisit"; entity_id = $entity; command = "ConfirmVisit"; environment = "business"; data_classes = @("confidential"); amount_cents = 100000
    }
    Check "async_submit_202" ($submit.status -eq 202 -and $submit.json.status -eq "queued") $submit
    $jobID = "job:$requestID"
    $job = WaitFor { $r = Http "GET" "/v1/tenants/$Tenant/eep/async/$jobID"; if ($r.json.status -eq "succeeded") { return $r } return $null } 25 "async job success"
    Check "async_job_succeeded" ($job.json.status -eq "succeeded" -and $job.json.attempts -ge 1) $job
    $session = Sql "SELECT status || '|' || execution_status || '|' || (SELECT count(*) FROM eoi_core.eep_event e WHERE e.tenant_id=s.tenant_id AND e.session_id=s.session_id) FROM eoi_core.eep_session s WHERE s.tenant_id='$Tenant' AND s.request_id='$requestID';"
    Check "async_session_and_events" ($session -eq "succeeded|success|4") $session

    $failEntity = "$Prefix-async-fail-entity"
    NewVisit $failEntity 100000 "2026-11-30T19:40:00+08:00"
    $failRequest = "$Prefix-async-fail"
    $failSubmit = Http "POST" "/v1/tenants/$Tenant/eep/async" @{
      request_id = $failRequest; requester_id = "config-operator"; grant_id = "$Prefix-grant-missing"; capability = "clinic.visit"; entity_type = "ClinicVisit"; entity_id = $failEntity; command = "ConfirmVisit"; environment = "business"; data_classes = @("confidential"); amount_cents = 100000
    }
    Check "async_failure_submit" ($failSubmit.status -eq 202) $failSubmit
    $failJob = "job:$failRequest"
    $forced = Sql "UPDATE eoi_core.eep_async_job SET attempts=2, status='queued', lease_until=NULL, updated_at=now() WHERE tenant_id='$Tenant' AND job_id='$failJob' RETURNING 1;"
    Check "async_failure_forced_third_attempt" ($forced -eq "1") $forced
    $failed = WaitFor { $r = Http "GET" "/v1/tenants/$Tenant/eep/async/$failJob"; if ($r.json.status -eq "failed") { return $r } return $null } 20 "async job failure"
    Check "async_retry_terminal_failed" ($failed.json.status -eq "failed" -and $failed.json.attempts -ge 3 -and $failed.json.last_error -match "grant") $failed
    $audit = Sql "SELECT status || '|' || error_code || '|' || (cause ILIKE '%grant%')::text FROM eoi_core.eep_failure_audit WHERE tenant_id='$Tenant' AND request_id='$failRequest' ORDER BY created_at DESC LIMIT 1;"
    Check "async_failure_audit" ($audit -like "failed|authorization_denied|true") $audit
    $failSession = Sql "SELECT status || '|' || execution_status FROM eoi_core.eep_session WHERE tenant_id='$Tenant' AND request_id='$failRequest';"
    Check "async_failure_session" ($failSession -eq "rejected|denied") $failSession
  }

  Step "step6_model_change_apply_rollback" {
    $objectiveID = "$Prefix-objective"
    $metric = "p9_change_$RunId"
    $plan = Http "POST" "/v1/tenants/$Tenant/operating/objectives/plan" @{
      id = $objectiveID; name = "P9 change verification"; owner = "clinic-owner"; metric = $metric; target = 100; direction = "increase"
    }
    Check "change_objective_created" ($plan.status -eq 201 -and $plan.json.objective.target -eq 100) $plan
    $activityID = $plan.json.activities[0].id
    $fact = Http "POST" "/v1/tenants/$Tenant/operating/facts" @{ metric = $metric; value = 80; unit = "score"; source = "p9-verify"; evidence = "run=$RunId" }
    Check "change_fact_written" ($fact.status -eq 201 -and $fact.json.value -eq 80) $fact
    $recompute = Http "POST" "/v1/tenants/$Tenant/operating/activities/$activityID/recompute"
    Check "change_variance" ($recompute.status -eq 200 -and $recompute.json.actual -eq 80 -and $recompute.json.variance -eq -20) $recompute
    $proposal = Http "POST" "/v1/tenants/$Tenant/operating/activities/$activityID/model-change-proposal"
    Check "change_proposal_created" ($proposal.status -eq 201 -and $proposal.json.status -eq "proposed") $proposal
    $proposalID = $proposal.json.id
    $earlyApply = Http "POST" "/v1/tenants/$Tenant/operating/model-change-proposals/$proposalID/apply" @{ patch = @{ target = 80 } }
    Check "change_apply_requires_approval" ($earlyApply.status -eq 409 -and $earlyApply.content -match "not approved") $earlyApply
    $decide = Http "POST" "/v1/tenants/$Tenant/operating/model-change-proposals/$proposalID/decide" @{ decision = "approved"; details = @{ reviewer = "run-$RunId" } }
    Check "change_decided_approved" ($decide.status -eq 200 -and $decide.json.decision -eq "approved") $decide
    $apply = Http "POST" "/v1/tenants/$Tenant/operating/model-change-proposals/$proposalID/apply" @{ patch = @{ target = 80 } }
    Check "change_applied" ($apply.status -eq 200 -and $apply.json.status -eq "applied" -and $apply.json.applied_version -like "objective:*") $apply
    $targetApplied = Sql "SELECT target FROM eoi_core.operating_objective WHERE tenant_id='$Tenant' AND objective_id='$objectiveID';"
    Check "change_objective_target_applied" ($targetApplied -eq "80") $targetApplied
    $draft = Sql "SELECT status FROM eoi_core.model_draft WHERE tenant_id='$Tenant' AND draft_id='draft:$proposalID';"
    Check "change_draft_snapshot_applied" ($draft -eq "applied") $draft
    $rollback = Http "POST" "/v1/tenants/$Tenant/operating/model-change-proposals/$proposalID/rollback"
    Check "change_rolled_back" ($rollback.status -eq 200 -and $rollback.json.status -eq "rolled_back") $rollback
    $targetRollback = Sql "SELECT target FROM eoi_core.operating_objective WHERE tenant_id='$Tenant' AND objective_id='$objectiveID';"
    Check "change_objective_target_restored" ($targetRollback -eq "100") $targetRollback
    $draftRollback = Sql "SELECT status FROM eoi_core.model_draft WHERE tenant_id='$Tenant' AND draft_id='draft:$proposalID';"
    Check "change_draft_snapshot_rolled_back" ($draftRollback -eq "rolled_back") $draftRollback
  }

  Step "step7_organization_policy" {
    $node = "$Prefix-node"
    $add = Http "POST" "/v1/tenants/$Tenant/organizations" @{ id = $node; name = "P9 policy node"; kind = "clinic" }
    Check "org_node_created" ($add.status -eq 201) $add
    $policy = Http "POST" "/v1/tenants/$Tenant/organizations/$node/policy" @{
      allowed_capabilities = @("clinic.visit"); denied_permissions = @(); max_concurrent_sessions = 1; max_daily_calls = 1; max_amount_cents = 100000; allowed_data_classes = @("confidential"); environments = @("business")
    }
    Check "org_policy_written" ($policy.status -eq 200 -and $policy.json.max_daily_calls -eq 1) $policy
    $entity1 = "$Prefix-org-1"
    NewVisit $entity1 100000 "2026-11-30T20:00:00+08:00"
    $approval1 = "$Prefix-approval-org-1"
    NewApproval $approval1 "ClinicVisit/${entity1}:clinic.confirm" "clinic-approver-a" | Out-Null
    $grant1 = NewGrant "$Prefix-grant-org-1" $entity1 @($approval1) 1
    Check "org_grant_1" ($grant1.status -eq 201) $grant1
    $exec1 = ExecuteVisit "$Prefix-exec-org-1" "$Prefix-grant-org-1" $entity1 100000 $node
    Check "org_policy_allows_first" ($exec1.status -eq 200) $exec1
    $entity2 = "$Prefix-org-2"
    NewVisit $entity2 100000 "2026-11-30T20:10:00+08:00"
    $approval2 = "$Prefix-approval-org-2"
    NewApproval $approval2 "ClinicVisit/${entity2}:clinic.confirm" "clinic-approver-a" | Out-Null
    $grant2 = NewGrant "$Prefix-grant-org-2" $entity2 @($approval2) 1
    Check "org_grant_2" ($grant2.status -eq 201) $grant2
    $exec2 = ExecuteVisit "$Prefix-exec-org-2" "$Prefix-grant-org-2" $entity2 100000 $node
    Check "org_daily_quota_denies_second" ($exec2.status -eq 403 -and $exec2.content -match "daily call quota") $exec2
  }

  Step "step8_provider_slo" {
    $provider = "p9-provider-$RunId"
    $cap = "clinic.visit"
    $values = @()
    for ($i = 0; $i -lt 10; $i++) {
      $success = if ($i -lt 6) { "true" } else { "false" }
      $values += "('$Tenant','$provider','$cap',$success,100,now() - interval '$((10-$i)) minutes')"
    }
    $insert = Sql "INSERT INTO eoi_core.provider_metric (tenant_id, provider_id, capability, success, latency_ms, observed_at) VALUES $($values -join ','); SELECT 'inserted';"
    Check "provider_metrics_inserted" ($insert -eq "inserted") $insert
    $slo = Http "GET" "/v1/tenants/$Tenant/providers/slo"
    Check "provider_slo_api" ($slo.status -eq 200 -and $slo.json.slo.Count -ge 1) $slo
    $row = $slo.json.slo | Where-Object { $_.provider_id -eq $provider -and $_.capability -eq $cap } | Select-Object -First 1
    Check "provider_slo_window_and_health" ($row -and $row.calls -eq 10 -and $row.successes -eq 6 -and [math]::Abs($row.health - 0.6) -lt 0.001) $row
  }

  Step "step9_device_offline_persistence" {
    $device = "$Prefix-device"
    $register = Http "POST" "/v1/tenants/$Tenant/devices" @{ id = $device; name = "P9 edge device"; kind = "edge_agent"; public_key = "p9-public-key-$RunId"; capabilities = @("clinic.visit"); status = "registered" }
    Check "device_registered_with_capability" ($register.status -eq 201 -and $register.json.capabilities -contains "clinic.visit" -and $register.json.challenge.Length -gt 8) $register
    $trust = Http "POST" "/v1/tenants/$Tenant/devices/$device/trust" @{ trusted = $true }
    Check "device_trusted" ($trust.status -eq 200 -and $trust.json.trusted -eq $true) $trust
    $grantID = "$Prefix-device-grant"
    $offline = Http "POST" "/v1/tenants/$Tenant/devices/$device/grants" @{ id = $grantID; operator_id = "config-operator"; capability = "clinic.visit"; entity_id = "$Prefix-device-entity"; command = "ConfirmVisit"; max_actions = 2; expires_in_seconds = 3600 }
    Check "offline_grant_issued" ($offline.status -eq 201 -and $offline.json.id -eq $grantID) $offline
    $actionID = "$Prefix-device-action"
    $exec = Http "POST" "/v1/tenants/$Tenant/devices/$device/offline/execute" @{ action = @{ id = $actionID; grant_id = $grantID; device_id = $device; operator_id = "config-operator"; capability = "clinic.visit"; entity_id = "$Prefix-device-entity"; command = "ConfirmVisit"; at = (Get-Date).ToUniversalTime().ToString("o") } }
    Check "offline_action_executed" ($exec.status -eq 200 -and $exec.json.result.status -eq "ack") $exec
    $sync = Http "POST" "/v1/tenants/$Tenant/devices/$device/offline/sync"
    Check "offline_sync_bundle" ($sync.status -eq 200 -and $sync.json.confirmed_grants.Count -ge 1) $sync
    $delivered = Sql "SELECT status || '|' || kind || '|' || coalesce(last_error,'') FROM eoi_core.device_outbox WHERE tenant_id='$Tenant' AND device_id='$device' ORDER BY seq DESC LIMIT 1;"
    Check "offline_result_persisted" ($delivered -like "delivered|result|*") $delivered
    $state = Http "GET" "/v1/tenants/$Tenant/devices/$device/offline/state"
    Check "offline_state_api" ($state.status -eq 200 -and $state.json.pending -eq 0) $state
  }

  Step "step10_understanding_draft_persistence" {
    $subject = "P9 understanding $RunId"
    $understand = Http "POST" "/v1/tenants/$Tenant/intelligence/understand" @{
      subject = $subject
      sources = @(@{ id = "src-$RunId"; kind = "document"; title = "P9 source"; text = "Our clinic strategy is patient access and the capability is scheduling." })
      facts = @(@{ domain = "strategy_model"; statement = "Patient access is the strategy"; source_ids = @("src-$RunId"); confidence = 80 })
      documents = @(@{ id = "src-$RunId"; title = "P9 source"; text = "Our clinic strategy is patient access and the capability is scheduling." })
    }
    Check "understanding_written" ($understand.status -eq 201 -and $understand.json.id.Length -gt 5) $understand
    $understandID = $understand.json.id
    $understandGet = Http "GET" "/v1/tenants/$Tenant/intelligence/understandings/$understandID"
    Check "understanding_read_back" ($understandGet.status -eq 200 -and $understandGet.json.subject -eq $subject) $understandGet
    $draft = Http "POST" "/v1/tenants/$Tenant/intelligence/drafts" @{ understanding_id = $understandID; id = "$Prefix-draft"; accountable_owner = "human:clinic-owner"; version = "p9-1.0.0" }
    Check "model_draft_written" ($draft.status -eq 201 -and $draft.json.id -eq "$Prefix-draft") $draft
    $draftGet = Http "GET" "/v1/tenants/$Tenant/intelligence/drafts/$Prefix-draft"
    Check "model_draft_read_back" ($draftGet.status -eq 200 -and $draftGet.json.accountable_owner -eq "human:clinic-owner") $draftGet
    $rows = Sql "SELECT (SELECT count(*) FROM eoi_core.enterprise_understanding WHERE tenant_id='$Tenant' AND understanding_id='$understandID') || '|' || (SELECT count(*) FROM eoi_core.model_draft WHERE tenant_id='$Tenant' AND draft_id='$Prefix-draft');"
    Check "understanding_draft_pg_rows" ($rows -eq "1|1") $rows
  }

  $report.ok = $true
} catch {
  $report.ok = $false
  $report.error = "$_"
  throw
} finally {
  Write-Host "writing P9 report..."
  $checkParts = foreach ($kv in $Checks.GetEnumerator()) { '"' + $kv.Key + '":' + ($kv.Value | ConvertTo-Json -Compress -Depth 4) }
  $stepParts = foreach ($s in @($Steps)) { $s | ConvertTo-Json -Compress -Depth 4 }
  $json = '{"run_id":' + ($RunId | ConvertTo-Json -Compress) +
    ',"base_url":' + ($BaseUrl | ConvertTo-Json -Compress) +
    ',"tenant":' + ($Tenant | ConvertTo-Json -Compress) +
    ',"default_tenant":' + ($DefaultTenant | ConvertTo-Json -Compress) +
    ',"started_at":' + ($StartedAt | ConvertTo-Json -Compress) +
    ',"finished_at":"' + (Get-Date).ToString('o') + '"' +
    ',"ok":' + $(if ($report.ok) { 'true' } else { 'false' }) +
    ',"steps":[' + ($stepParts -join ',') + ']' +
    ',"checks":{' + ($checkParts -join ',') + '}}'
  Write-Host "serialized P9 report ($($json.Length) chars)"
  Set-Content -Path $ReportPath -Value $json -Encoding utf8
  Write-Host "report $ReportPath ok=$($report.ok)"
}
