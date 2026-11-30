param(
  [string]$BaseUrl = "http://127.0.0.1:18100",
  [string]$Token = "config-test-token-0123456789abcdef",
  [string]$Tenant = "demo",
  [string]$ViewerTenant = "p5viewer",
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
$ReportPath = Join-Path $Artifacts "p5_verification.json"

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
  $text = if ($Detail -is [string]) { $Detail } else { try { $Detail | ConvertTo-Json -Depth 6 -Compress } catch { "$Detail" } }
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

$report = [ordered]@{
  at = (Get-Date).ToString("o")
  ok = $false
  batches = @("P5-A1", "P5-A2", "P5-A3", "P5-A4", "P5-A5", "P5-B1", "P5-B2", "P5-B3", "P5-B4", "P5-B5")
  service_pid = $null
  steps = $Steps
  checks = $Checks
}

try {
  $pidFile = Join-Path $Artifacts "p5-service.pid"
  if (Test-Path $pidFile) { $report.service_pid = [int](Get-Content $pidFile -Raw) }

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
    Step "go_tests_p5" {
      Push-Location $Root
      try {
        go test -count=1 ./internal/kernel ./internal/model ./internal/intelligence ./internal/organization ./internal/device ./internal/capability ./internal/toolgateway ./internal/api ./internal/pg
        if ($LASTEXITCODE -ne 0) { throw "P5 go tests failed" }
      } finally { Pop-Location }
    }
  }

  Step "p5a_domain_packs" {
    Push-Location $Root
    try {
      $output = & (Join-Path $Root "bin\eoi-core-full.exe") validate -packs domainpacks 2>&1
      if ($LASTEXITCODE -ne 0) { throw "validate failed: $output" }
      $lines = @($output | Where-Object { $_ -match "^\S+ \S+ \S+" })
      Check "six_domain_packs_validated" ($lines.Count -ge 6) $lines
      Check "manufacturing_and_retail_present" (($lines -join "`n") -match "manufacturing" -and ($lines -join "`n") -match "retail") $lines

      $badDir = Join-Path $Artifacts "p5-bad-pack-$Stamp"
      New-Item -ItemType Directory -Force -Path $badDir | Out-Null
      $raw = Get-Content (Join-Path $Root "domainpacks\clinic_pilot.json") -Raw -Encoding UTF8
      $raw = $raw.Replace('"metric:visit_completion"', '"unknown:visit_completion"')
      [System.IO.File]::WriteAllText((Join-Path $badDir "clinic_pilot.json"), $raw, (New-Object System.Text.UTF8Encoding($false)))
      $oldEA = $ErrorActionPreference
      $ErrorActionPreference = "Continue"
      try {
        $bad = & (Join-Path $Root "bin\eoi-core-full.exe") validate -packs $badDir 2>&1
        $badCode = $LASTEXITCODE
      } finally {
        $ErrorActionPreference = $oldEA
      }
      Check "eom_unknown_kind_rejected" ($badCode -ne 0) $bad
    } finally { Pop-Location }
  }

  Step "p5a_understanding_and_draft" {
    $understand = Http "POST" "/v1/tenants/$Tenant/intelligence/understand" ([ordered]@{
      subject = "P5 verify enterprise understanding"; sources = @(
        [ordered]@{ id = "doc-strategy"; title = "strategy memo" },
        [ordered]@{ id = "doc-market"; title = "market notes" }
      ); facts = @(
        [ordered]@{ domain = "strategy_model"; statement = "grow recurring revenue from clinics"; source_ids = @("doc-strategy"); confidence = 70 },
        [ordered]@{ domain = "market_customer_model"; statement = "serve small clinics with predictable scheduling"; source_ids = @("doc-market"); confidence = 65 },
        [ordered]@{ domain = "governance_model"; statement = "human owner approves pricing exceptions"; source_ids = @("doc-strategy"); confidence = 80 }
      )
    })
    Check "understanding_status" ($understand.status -eq 201) $understand.status
    Check "understanding_nine_domains" (@($understand.json.coverage).Count -eq 9) @($understand.json.coverage).Count
    Check "understanding_has_gaps" (@($understand.json.gaps).Count -ge 1) @($understand.json.gaps).Count
    $uid = $understand.json.id
    Check "understanding_id" (-not [string]::IsNullOrWhiteSpace($uid)) $uid

    $draft = Http "POST" "/v1/tenants/$Tenant/intelligence/drafts" ([ordered]@{
      understanding_id = $uid; accountable_owner = "human:p5-owner"; id = "p5-draft-$Stamp"; version = "0.1.0"
    })
    Check "draft_status" ($draft.status -eq 201) $draft.status
    Check "draft_is_proposed" ($draft.json.status -eq "proposed" -and $draft.json.digest) @{ status = $draft.json.status; digest = $draft.json.digest }
    Check "draft_compiled_eight_stages" (@($draft.json.compilation.stages).Count -ge 8) @($draft.json.compilation.stages).Count

    $agentOwner = Http "POST" "/v1/tenants/$Tenant/intelligence/drafts" ([ordered]@{
      understanding_id = $uid; accountable_owner = "agent:p5-bot"; id = "p5-draft-agent-$Stamp"
    })
    Check "agent_owner_rejected" ($agentOwner.status -eq 400) $agentOwner.status
  }

  Step "p5a_analysis" {
    $analysis = Http "POST" "/v1/tenants/$Tenant/intelligence/analyze" ([ordered]@{
      objective = [ordered]@{ id = "p5-objective-$Stamp"; name = "P5 verify growth"; owner = "human:p5-owner"; metric = "revenue"; target = 100; direction = "increase" }
      actual = 80
      activity = [ordered]@{ id = "p5-activity-$Stamp"; tasks = @(@{ id = "task-1"; status = "completed" }, @{ id = "task-2"; status = "completed" }) }
    })
    Check "analysis_status" ($analysis.status -eq 201) $analysis.status
    Check "analysis_goal_not_met" ($analysis.json.goal_met -eq $false) $analysis.json.goal_met
    $goalFinding = @($analysis.json.findings | Where-Object { $_.kind -eq "goal_miss" })
    Check "analysis_evidence_bound" ($goalFinding.Count -eq 1 -and $goalFinding[0].evidence[0] -match "metric:revenue") $goalFinding

    $eval = Http "GET" "/v1/tenants/$Tenant/intelligence/evaluations"
    Check "evaluation_runs" ($eval.status -eq 200 -and @($eval.json.report.cases).Count -ge 6) $eval.status
    Check "evaluation_all_passed" ($eval.json.report.failed -eq 0) $eval.json.report
  }

  Step "p5a_tools_production_allowlist" {
    $tools = Http "GET" "/v1/tenants/$Tenant/tools"
    Check "tools_status" ($tools.status -eq 200) $tools.status
    $names = @($tools.json.tools)
    Check "demo_fixture_absent" (-not ($names -contains "fixture.list") -and -not ($names -contains "fixture.read")) $names
  }

  Step "p5b_organization_inheritance" {
    $rootID = "p5-org-root-$Stamp"
    $childID = "p5-org-child-$Stamp"
    $root = Http "POST" "/v1/tenants/$Tenant/organizations" ([ordered]@{
      id = $rootID; name = "P5 Group"; model_package_id = "clinic_pilot"; capabilities = @("clinic.visit")
    })
    Check "org_root_status" ($root.status -eq 201) $root.status
    $child = Http "POST" "/v1/tenants/$Tenant/organizations" ([ordered]@{
      id = $childID; name = "P5 Clinic"; parent_id = $rootID; capabilities = @("clinic.followup")
    })
    Check "org_child_status" ($child.status -eq 201) $child.status
    $model = Http "GET" "/v1/tenants/$Tenant/organizations/$childID/model"
    Check "org_model_inherited" ($model.status -eq 200 -and $model.json.model_package_id -eq "clinic_pilot" -and $model.json.inherited_from -eq $rootID) $model.json
    $scope = Http "GET" "/v1/tenants/$Tenant/organizations/$childID/scope"
    Check "org_capability_scope" ($scope.status -eq 200 -and @($scope.json.capabilities).Count -eq 2) $scope.json
    $deleteParent = Http "DELETE" "/v1/tenants/$Tenant/organizations/$rootID"
    Check "org_parent_delete_rejected" ($deleteParent.status -eq 400) $deleteParent.status
    $viewerOrg = Http "POST" "/v1/tenants/$ViewerTenant/organizations" ([ordered]@{ id = "p5-viewer-org-$Stamp"; name = "Viewer Org" }) $ViewerTenant
    Check "viewer_org_created" ($viewerOrg.status -eq 201) $viewerOrg.status
    $cross = Http "GET" "/v1/tenants/$ViewerTenant/organizations/$rootID" $null $ViewerTenant
    Check "org_cross_tenant_hidden" ($cross.status -eq 404) $cross.status
  }

  Step "p5b_device_offline_runtime" {
    $deviceID = "p5-edge-$Stamp"
    $register = Http "POST" "/v1/tenants/$Tenant/devices" ([ordered]@{
      id = $deviceID; name = "P5 edge dispenser"; kind = "edge_agent"; public_key = "p5-public-key-$Stamp"
    })
    Check "device_register_status" ($register.status -eq 201) $register.status
    $trust = Http "POST" "/v1/tenants/$Tenant/devices/$deviceID/trust" @{ trusted = $true }
    Check "device_trust" ($trust.status -eq 200 -and $trust.json.trusted -eq $true) $trust.json
    $untriedGrant = Http "GET" "/v1/tenants/$Tenant/devices/$deviceID/grants"
    Check "device_grants_empty" ($untriedGrant.status -eq 200 -and @($untriedGrant.json.grants).Count -eq 0) $untriedGrant.json

    $grantID = "p5-grant-$Stamp"
    $grant = Http "POST" "/v1/tenants/$Tenant/devices/$deviceID/grants" ([ordered]@{
      id = $grantID; operator_id = "human:p5-operator"; capability = "device.dispense"; command = "Dispense";
      entity_id = "job-$Stamp"; max_actions = 2; expires_in_seconds = 600
    })
    Check "device_grant_status" ($grant.status -eq 201) $grant.status
    $action = @{
      grant_id = $grantID; device_id = $deviceID; operator_id = "human:p5-operator";
      capability = "device.dispense"; command = "Dispense"; entity_id = "job-$Stamp"
    }
    $first = $action.Clone(); $first.id = "p5-action-1-$Stamp"
    $exec1 = Http "POST" "/v1/tenants/$Tenant/devices/$deviceID/offline/execute" @{ action = $first }
    Check "offline_action_ack" ($exec1.status -eq 200 -and $exec1.json.result.status -eq "ack") $exec1.json
    $second = $action.Clone(); $second.id = "p5-action-2-$Stamp"
    $exec2 = Http "POST" "/v1/tenants/$Tenant/devices/$deviceID/offline/execute" @{ action = $second; simulate_failure = $true }
    Check "offline_unknown_no_retry" ($exec2.status -eq 200 -and $exec2.json.result.status -eq "unknown") $exec2.json
    $third = $action.Clone(); $third.id = "p5-action-3-$Stamp"
    $exec3 = Http "POST" "/v1/tenants/$Tenant/devices/$deviceID/offline/execute" @{ action = $third }
    Check "offline_budget_exhausted" ($exec3.status -eq 200 -and $exec3.json.result.status -eq "rejected") $exec3.json
    $sync = Http "POST" "/v1/tenants/$Tenant/devices/$deviceID/offline/sync"
    Check "offline_sync_acks" ($sync.status -eq 200 -and @($sync.json.acks).Count -eq 3) $sync.json
    $sync2 = Http "POST" "/v1/tenants/$Tenant/devices/$deviceID/offline/sync"
    Check "offline_sync_idempotent" ($sync2.status -eq 200 -and @($sync2.json.acks | Where-Object { $_.status -eq "accepted" }).Count -eq 3) $sync2.json
  }

  Step "p5b_capability_network" {
    $provision = Http "POST" "/v1/platform/tenants" ([ordered]@{ tenant_id = $ViewerTenant; name = "P5 Viewer"; plan_code = "free" })
    Check "viewer_tenant_provisioned" ($provision.status -eq 201 -or $provision.status -eq 409 -or $provision.status -eq 400) $provision.status
    $offerID = "p5-offer-$Stamp"
    $offer = Http "POST" "/v1/tenants/$Tenant/capability-network/offers" ([ordered]@{
      id = $offerID; capability = "clinic.visit"; name = "P5 shared visit capacity"; environments = @("business"); quality = 90
    })
    Check "network_offer_published" ($offer.status -eq 201 -and $offer.json.offer.visibility -eq "private") $offer.json
    $before = Http "GET" "/v1/tenants/$ViewerTenant/capability-network" $null $ViewerTenant
    Check "network_private_invisible" ($before.status -eq 200 -and -not (@($before.json.offers | Where-Object { $_.id -eq $offerID }).Count -gt 0)) $before.json
    $share = Http "POST" "/v1/tenants/$Tenant/capability-network/offers/$offerID/shares" @{ to_tenant = $ViewerTenant; expires_in_minutes = 30 }
    Check "network_share_status" ($share.status -eq 201) $share.status
    $after = Http "GET" "/v1/tenants/$ViewerTenant/capability-network" $null $ViewerTenant
    Check "network_shared_visible" ($after.status -eq 200 -and (@($after.json.offers | Where-Object { $_.id -eq $offerID }).Count -eq 1)) $after.json
    $read = Http "GET" "/v1/tenants/$ViewerTenant/capability-network/offers/$offerID" $null $ViewerTenant
    Check "network_shared_read" ($read.status -eq 200) $read.status
    $revoke = Http "DELETE" "/v1/tenants/$Tenant/capability-network/offers/$offerID/shares/$ViewerTenant"
    Check "network_share_revoked" ($revoke.status -eq 200) $revoke.status
    $gone = Http "GET" "/v1/tenants/$ViewerTenant/capability-network" $null $ViewerTenant
    Check "network_revoked_invisible" ($gone.status -eq 200 -and -not (@($gone.json.offers | Where-Object { $_.id -eq $offerID }).Count -gt 0)) $gone.json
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
