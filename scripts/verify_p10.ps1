param(
  [string]$BaseUrl = "http://127.0.0.1:18100",
  [string]$Token = "config-test-token-0123456789abcdef",
  [string]$Tenant = "demo",
  [string]$TestDsn = "postgres://postgres:postgres@127.0.0.1:55432/eoi_core_test?sslmode=disable",
  [string]$AppDsn = "postgres://eoi_app:eoi_app@127.0.0.1:55432/eoi_core_test?sslmode=disable",
  [string]$RunId = (Get-Date -Format "yyyyMMddHHmmss"),
  [string]$OnlyStep = ""
)
$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
$Artifacts = Join-Path $Root "artifacts"
New-Item -ItemType Directory -Force -Path $Artifacts | Out-Null
$Steps = @()
$Checks = [ordered]@{}
$ReportPath = Join-Path $Artifacts "p10_verification.json"
$StartedAt = (Get-Date).ToString("o")
$Prefix = "p10-$RunId"
$env:EOI_TEST_DSN = $TestDsn
$env:EOI_PG_APP_DSN = $AppDsn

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
function GoTest([string]$Package, [string]$Pattern) {
  Push-Location $Root
  try {
    $goArgs = @("test", $Package, "-count=1")
    if ($Pattern -ne "") { $goArgs += @("-run", $Pattern) }
    $out = & go @goArgs 2>&1
    $code = $LASTEXITCODE
  } finally { Pop-Location }
  return [ordered]@{ code = $code; output = (($out | Out-String).Trim()) }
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

Step "p0_execution_closure_and_contract" {
  $closure = GoTest "./internal/pg" "^TestExecutionClosure$"
  Check "execution_closure_e2e" ($closure.code -eq 0) $closure.output
  $contract = GoTest "./internal/capability" "^TestContractValidationAndCompatibility$"
  Check "capability_contract_validation" ($contract.code -eq 0) $contract.output
}
Step "p0_eom_runtime_and_llm_understanding" {
  $eom = GoTest "./internal/pg" "TestEOM"
  Check "eom_derives_plan_graph" ($eom.code -eq 0) $eom.output
  $draft = GoTest "./internal/intelligence" "TestDraft"
  Check "llm_draft_and_fallback" ($draft.code -eq 0) $draft.output
}
Step "p0_agent_autonomy" {
  $agent = GoTest "./internal/pg" "^TestAgentLoopEnforcesGatesBeforeExecution$"
  Check "agent_step_gates" ($agent.code -eq 0) $agent.output
}
Step "p1_audit_worm_and_rls" {
  $worm = GoTest "./internal/auditarchive" ""
  Check "audit_filestore_write_once" ($worm.code -eq 0) $worm.output
  $rls = GoTest "./internal/pg" "TestFullRLSMatrix|TestPostgresServiceEndToEnd"
  Check "tenant_rls_matrix" ($rls.code -eq 0) $rls.output
}
Step "p1_lease_fencing_and_model_release" {
  $lease = GoTest "./internal/pg" "TestProviderJobLeaseFencing|TestProviderConcurrentClaimsNeverDuplicate|TestAsyncJobFencingRejectsStaleWorker"
  Check "lease_fencing_and_concurrent_claims" ($lease.code -eq 0) $lease.output
  $release = GoTest "./internal/pg" "^TestModelChangeDerivesRelease$"
  Check "model_release_derivation" ($release.code -eq 0) $release.output
}
Step "p1_organization_identity_and_device_signature" {
  $org = GoTest "./internal/pg" "TestOrganizationMemberPersistence|TestDeviceChallengeSingleUse"
  Check "organization_member_persistence" ($org.code -eq 0) $org.output
  $device = GoTest "./internal/api" "TestP5OrganizationMembersBindPeople|TestP5DeviceOfflineExecuteVerifiesSignature"
  Check "device_signature_and_replay" ($device.code -eq 0) $device.output
}
Step "p2_commercial_gates" {
  $gates = GoTest "./internal/pg" "TestPlanSeatAndFeatureGates|TestSubscriptionInvoicesAreGeneratedOnce"
  Check "seat_feature_invoice_gates" ($gates.code -eq 0) $gates.output
}
Step "p2_full_regression" {
  $full = GoTest "./..." ""
  Check "go_test_all" ($full.code -eq 0) $full.output
  $full.output | Out-File -Encoding utf8 (Join-Path $Artifacts "p10-go-test.log")
}
Step "p2_static_checks" {
  Push-Location $Root
  try {
    $vet = & go vet ./... 2>&1
    $vetCode = $LASTEXITCODE
    $build = & go build -o bin\eoi-core-full.exe .\cmd\eoi-core 2>&1
    $buildCode = $LASTEXITCODE
  } finally { Pop-Location }
  Check "go_vet_all" ($vetCode -eq 0) (($vet | Out-String).Trim())
  Check "go_build_binary" ($buildCode -eq 0) (($build | Out-String).Trim())
}
Step "p2_live_routes_and_p9_artifact" {
  $health = Http "GET" "/healthz"
  Check "live_health" ($health.status -eq 200 -and $health.json.status -eq "ok") $health
  $members = Http "GET" "/v1/tenants/$Tenant/organizations/org-root/members"
  Check "live_member_list_route" ($members.status -eq 200 -and $null -ne $members.json.members) $members
  $challenge = Http "POST" "/v1/tenants/$Tenant/devices/$Prefix-no-such-device/challenge"
  Check "live_device_challenge_route" ($challenge.status -eq 404) $challenge
  $invoice = Http "POST" "/v1/platform/invoices/generate" @{ period_start = "bad" }
  Check "live_invoice_generate_route" ($invoice.status -eq 400) $invoice
  $p9Path = Join-Path $Artifacts "p9_verification.json"
  $p9 = $null
  if (Test-Path $p9Path) { $p9 = Get-Content $p9Path -Raw | ConvertFrom-Json }
  Check "p9_regression_artifact_ok" ($null -ne $p9 -and $p9.ok -eq $true) ([ordered]@{ path = $p9Path; run_id = $p9.run_id; ok = $p9.ok })
}

$FinishedAt = (Get-Date).ToString("o")
$Failed = @($Steps | Where-Object { $_.status -ne "pass" }).Count
$Report = [ordered]@{
  run_id = $Prefix
  started_at = $StartedAt
  finished_at = $FinishedAt
  ok = ($Failed -eq 0)
  steps = $Steps
  checks = $Checks
  test_dsn = $TestDsn
  app_dsn = $AppDsn
}
$Report | ConvertTo-Json -Depth 10 | Out-File -Encoding utf8 $ReportPath
Write-Host "writing P10 report..."
Write-Host "serialized P10 report ($((Get-Content $ReportPath -Raw).Length) chars)"
Write-Host "report $ReportPath ok=$($Report.ok)"
if (-not $Report.ok) { exit 1 }
