param(
  [string]$BaseUrl = "http://127.0.0.1:18100",
  [string]$Token = "config-test-token-0123456789abcdef",
  [string]$Tenant = "demo",
  [string]$Psql = "D:\Program Files\PostgreSQL\17\bin\psql.exe",
  [string]$OwnerDsn = "postgres://postgres:postgres@127.0.0.1:55432/eoi_core?sslmode=disable",
  [string]$TestDsn = "postgres://postgres:postgres@127.0.0.1:55432/eoi_core_test?sslmode=disable",
  [string]$AppDsn = "postgres://eoi_app:eoi_app@127.0.0.1:55432/eoi_core_test?sslmode=disable",
  [string]$RunId = (Get-Date -Format "yyyyMMddHHmmss"),
  [string]$OnlyStep = ""
)
$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
$Artifacts = Join-Path $Root "artifacts"
$Exe = Join-Path $Root "bin\eoi-core-full.exe"
New-Item -ItemType Directory -Force -Path $Artifacts | Out-Null
$Steps = @()
$Checks = [ordered]@{}
$ReportPath = Join-Path $Artifacts "p11_verification.json"
$StartedAt = (Get-Date).ToString("o")
$Prefix = "p11-$RunId"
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
function Sql([string]$Query) {
  $out = & $Psql $OwnerDsn -t -A -q -F "|" -c $Query 2>&1
  if ($LASTEXITCODE -ne 0) { throw "psql failed: $out" }
  return ($out -join "`n").Trim()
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
function RunExe([string[]]$Arguments, [hashtable]$Overrides = @{}) {
  $psi = [System.Diagnostics.ProcessStartInfo]::new($Exe)
  $psi.WorkingDirectory = $Root
  $psi.UseShellExecute = $false
  $psi.RedirectStandardOutput = $true
  $psi.RedirectStandardError = $true
  foreach ($arg in $Arguments) { $psi.ArgumentList.Add($arg) }
  foreach ($key in @($psi.Environment.Keys)) {
    if ($key -like "EOI_*" -or $key -like "AWS_*") { [void]$psi.Environment.Remove($key) }
  }
  foreach ($item in $Overrides.GetEnumerator()) { $psi.Environment[$item.Key] = [string]$item.Value }
  $proc = [System.Diagnostics.Process]::Start($psi)
  $stdout = $proc.StandardOutput.ReadToEnd()
  $stderr = $proc.StandardError.ReadToEnd()
  $proc.WaitForExit()
  return [ordered]@{ code = $proc.ExitCode; output = (($stdout + "`n" + $stderr).Trim()) }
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

Step "pilot_cleanup" {
  $tenants = Sql "SELECT string_agg(tenant_id, ',' ORDER BY tenant_id) FROM eoi_core.tenant;"
  Check "only_real_tenants_remain" ($tenants -eq "clinic,demo") $tenants
  $foreign = Sql "SELECT count(*) FROM eoi_core.tenant WHERE tenant_id NOT IN ('demo','clinic');"
  Check "no_test_prefix_tenants" ($foreign -eq "0") $foreign
  $backup = Join-Path $Artifacts "pilot-before-cleanup.dump"
  Check "cleanup_backup_exists" ((Test-Path $backup) -and ((Get-Item $backup).Length -gt 0)) $backup
}
Step "provider_registry_single_source" {
  $registry = GoTest "./internal/pg" "TestProviderConnectionIsCanonicalOffer|TestExecutionClosure"
  Check "provider_registry_tests" ($registry.code -eq 0) $registry.output
  $missing = Sql "SELECT count(*) FROM eoi_core.provider_connection c LEFT JOIN eoi_core.capability_provider p ON p.tenant_id=c.tenant_id AND p.provider_id=c.provider_id WHERE p.provider_id IS NULL;"
  Check "every_connection_has_offer" ($missing -eq "0") $missing
  $orphan = Sql "SELECT count(*) FROM eoi_core.capability_provider p WHERE p.kind='http' AND NOT EXISTS (SELECT 1 FROM eoi_core.provider_connection c WHERE c.tenant_id=p.tenant_id AND c.provider_id=p.provider_id);"
  Check "no_orphan_http_offers" ($orphan -eq "0") $orphan
  $synthetic = Sql "SELECT count(*) FROM eoi_core.capability_provider WHERE provider_id LIKE 'connection:%';"
  Check "no_synthetic_connection_ids" ($synthetic -eq "0") $synthetic
}
Step "production_preflight" {
  $unit = GoTest "./internal/preflight" ""
  Check "preflight_unit_tests" ($unit.code -eq 0) $unit.output
  $archive = Join-Path $Root "artifacts\audit-archive"
  $safe = RunExe @("preflight") @{
    EOI_ENV = "production"; EOI_AUTH = "jwt"; EOI_JWT_ISSUER = "https://id.example.com"
    EOI_KMS = "vault"; EOI_VAULT_ADDR = "https://vault.example.com"; EOI_VAULT_TOKEN = "token"; EOI_VAULT_KEY = "eoi"
    EOI_REQUIRE_SIGNED_MODEL = "1"; EOI_MODEL_SIGNING_KEY = "prod-model-signing-key-0123456789"
    EOI_MODEL_KEY_ID = "prod-key-1"; EOI_GRANT_SIGNING_KEY = "prod-grant-signing-key-0123456789"
    EOI_AUDIT_ARCHIVE_DIR = $archive; EOI_TENANTS = "clinic"; EOI_RATE_STORE = "postgres"
    EOI_PG_DSN = "postgres://eoi_prod:strong-password@db.example.com:5432/eoi?sslmode=require"
    EOI_SESSION_SECRET = "prod-session-secret-0123456789abcdef"
  }
  Check "safe_production_config_passes" ($safe.code -eq 0 -and $safe.output -like "*preflight ok*") $safe
  $unsafe = RunExe @("preflight") @{
    EOI_ENV = "production"; EOI_AUTH = "static"; EOI_KMS = "local"; EOI_REQUIRE_SIGNED_MODEL = "0"
  }
  Check "unsafe_production_config_rejected" ($unsafe.code -ne 0 -and $unsafe.output -like "*auth_static*") $unsafe
  $guard = RunExe @("serve", "-config", "deploy\local-pilot.env", "-addr", "127.0.0.1:18199") @{ EOI_ENV = "production" }
  Check "serve_refuses_unsafe_production" ($guard.code -ne 0 -and $guard.output -like "*production preflight failed*") $guard
}
Step "full_regression" {
  $full = GoTest "./..." ""
  Check "go_test_all" ($full.code -eq 0) $full.output
  $full.output | Out-File -Encoding utf8 (Join-Path $Artifacts "p11-go-test.log")
}
Step "static_checks" {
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
Step "p9_regression" {
  Push-Location $Root
  try {
    $out = & pwsh -NoProfile -ExecutionPolicy Bypass -File scripts\verify_p9.ps1 2>&1
    $code = $LASTEXITCODE
  } finally { Pop-Location }
  Check "p9_script_passed" ($code -eq 0) (($out | Out-String).Trim())
  $p9Path = Join-Path $Artifacts "p9_verification.json"
  $p9 = Get-Content $p9Path -Raw | ConvertFrom-Json
  $checkCount = ($p9.checks.PSObject.Properties | Measure-Object).Count
  Check "p9_report_complete" ($p9.ok -eq $true -and $p9.steps.Count -eq 10 -and $checkCount -ge 79) ([ordered]@{ run_id = $p9.run_id; steps = $p9.steps.Count; checks = $checkCount })
}
Step "live_registry" {
  $health = Http "GET" "/healthz"
  Check "live_health" ($health.status -eq 200 -and $health.json.status -eq "ok") $health
  $conns = Sql "SELECT count(*) FROM eoi_core.provider_connection WHERE tenant_id='$Tenant' AND provider_id='p6-http';"
  Check "live_connection_present" ($conns -eq "1") $conns
  $offers = Http "GET" "/v1/tenants/$Tenant/capabilities/providers"
  $count = 0
  foreach ($p in @($offers.json.providers)) { if ($p.id -eq "p6-http") { $count++ } }
  Check "live_offer_projected_once" ($offers.status -eq 200 -and $count -eq 1) $offers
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
Write-Host "writing P11 report..."
Write-Host "serialized P11 report ($((Get-Content $ReportPath -Raw).Length) chars)"
Write-Host "report $ReportPath ok=$($Report.ok)"
if (-not $Report.ok) { exit 1 }
