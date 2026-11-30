param(
  [string]$Dsn = 'postgres://eoi_app:eoi_app@127.0.0.1:55432/eoi_core?sslmode=disable',
  [string]$Config = 'E:\CodeHub\EOI-Core\deploy\local-pilot.env',
  [switch]$SkipBuild
)

$ErrorActionPreference = 'Stop'
$Root = Split-Path -Parent $PSScriptRoot
$Bin = Join-Path $Root 'bin\eoi-core-full.exe'
$Artifacts = Join-Path $Root 'artifacts'
$Token = 'config-test-token-0123456789abcdef'
$Stamp = Get-Date -Format 'yyyyMMdd_HHmmss'
$Steps = @()
$Checks = [ordered]@{}
$ReportPath = Join-Path $Artifacts 'p3a_verification.json'

function Step([string]$Name, [scriptblock]$Action) {
  $sw = [Diagnostics.Stopwatch]::StartNew()
  try {
    & $Action
    $sw.Stop()
    $script:Steps += [ordered]@{ name = $Name; status = 'pass'; seconds = [math]::Round($sw.Elapsed.TotalSeconds, 2) }
    Write-Host "[pass] $Name ($([math]::Round($sw.Elapsed.TotalSeconds, 2))s)"
  } catch {
    $sw.Stop()
    $script:Steps += [ordered]@{ name = $Name; status = 'fail'; seconds = [math]::Round($sw.Elapsed.TotalSeconds, 2); error = "$_" }
    throw "$Name failed: $_"
  }
}

function Check([string]$Name, [bool]$Ok, $Detail) {
  $script:Checks[$Name] = [ordered]@{ ok = $Ok; detail = $Detail }
  if (-not $Ok) { throw "$Name failed: $($Detail | ConvertTo-Json -Depth 20 -Compress)" }
  Write-Host "check $Name"
}

function PortOpen([int]$Port) {
  try {
    $client = [Net.Sockets.TcpClient]::new()
    $iar = $client.BeginConnect('127.0.0.1', $Port, $null, $null)
    $ok = $iar.AsyncWaitHandle.WaitOne(1000, $false) -and $client.Connected
    $client.Close()
    return $ok
  } catch { return $false }
}

function StopPort([int]$Port) {
  $owners = @(Get-NetTCPConnection -LocalPort $Port -State Listen -ErrorAction SilentlyContinue | Select-Object -ExpandProperty OwningProcess -ErrorAction SilentlyContinue)
  foreach ($processId in ($owners | Where-Object { $_ } | Select-Object -Unique)) {
    Stop-Process -Id $processId -Force -ErrorAction SilentlyContinue
  }
}

function WaitReady([string]$BaseURL, [int]$Seconds = 30) {
  $deadline = (Get-Date).AddSeconds($Seconds)
  while ((Get-Date) -lt $deadline) {
    try {
      $r = Invoke-RestMethod "$BaseURL/healthz" -TimeoutSec 2
      if ($r.status -eq 'ok') { return }
    } catch { Start-Sleep -Milliseconds 300 }
  }
  throw "server did not become ready: $BaseURL"
}

function EnsureDex {
  if (PortOpen 5556) { return }
  $dex = Join-Path $Root 'tools\bin\dex.exe'
  if (-not (Test-Path $dex)) { throw "Dex binary missing: $dex" }
  Start-Process -FilePath $dex -ArgumentList @('serve', (Join-Path $Root 'deploy\oidc\dex-config.yaml')) `
    -WorkingDirectory $Root -RedirectStandardOutput (Join-Path $Artifacts 'dex.log') `
    -RedirectStandardError (Join-Path $Artifacts 'dex.err.log') | Out-Null
  $deadline = (Get-Date).AddSeconds(20)
  while ((Get-Date) -lt $deadline) {
    try {
      Invoke-RestMethod 'http://127.0.0.1:5556/dex/.well-known/openid-configuration' -TimeoutSec 2 | Out-Null
      return
    } catch { Start-Sleep -Milliseconds 500 }
  }
  throw 'Dex did not become ready on 5556'
}

function HttpAt([string]$BaseURL, [string]$Tenant, [string]$Method, [string]$Path, $Body = $null) {
  $headers = @{ 'X-Tenant-ID' = $Tenant; Authorization = "Bearer $Token" }
  $uri = "$BaseURL$Path"
  if ($null -eq $Body) {
    $response = Invoke-WebRequest -Uri $uri -Method $Method -Headers $headers -UseBasicParsing -SkipHttpErrorCheck
  } else {
    $headers['Content-Type'] = 'application/json'
    $response = Invoke-WebRequest -Uri $uri -Method $Method -Headers $headers -Body ($Body | ConvertTo-Json -Depth 20 -Compress) -UseBasicParsing -SkipHttpErrorCheck
  }
  $json = $null
  try { $json = $response.Content | ConvertFrom-Json } catch {}
  return [ordered]@{ status = [int]$response.StatusCode; headers = $response.Headers; content = $response.Content; json = $json }
}

function WaitHttpStatus([string]$BaseURL, [int]$Expected, [int]$TimeoutMs = 5000) {
  $start = [Diagnostics.Stopwatch]::StartNew()
  while ($start.ElapsedMilliseconds -lt $TimeoutMs) {
    $r = HttpAt $BaseURL 'demo' 'GET' '/v1/tenants/demo/model'
    if ($r.status -eq $Expected) {
      $start.Stop()
      return [math]::Round($start.Elapsed.TotalMilliseconds, 1)
    }
    Start-Sleep -Milliseconds 100
  }
  $start.Stop()
  throw "status $Expected not observed on $BaseURL within ${TimeoutMs}ms (last=$($r.status))"
}

function MetricValue([string]$BaseURL, [string]$Name) {
  $text = (Invoke-WebRequest -Uri "$BaseURL/metrics" -UseBasicParsing).Content
  $line = @($text -split "`n" | Where-Object { $_ -match "^$([regex]::Escape($Name)) " })[0]
  if (-not $line) { return $null }
  return [double](($line -split ' ')[1])
}

$report = [ordered]@{
  at = (Get-Date).ToString('o')
  ok = $false
  base_urls = @('http://127.0.0.1:18100', 'http://127.0.0.1:18101')
  steps = $Steps
  checks = $Checks
}

$pids = @()
try {
  if (-not $SkipBuild) {
    Step 'build' {
      Push-Location $Root
      try {
        go build ./...
        if ($LASTEXITCODE -ne 0) { throw 'go build failed' }
        go build -o $Bin ./cmd/eoi-core
        if ($LASTEXITCODE -ne 0) { throw 'binary build failed' }
      } finally { Pop-Location }
    }
    Step 'go_test_all' {
      # The live server runs a provider worker against the same PostgreSQL
      # database. Stop it before the package tests so the worker cannot claim
      # a job that an integration test expects to process itself.
      StopPort 18100
      StopPort 18101
      Start-Sleep -Milliseconds 500
      Push-Location $Root
      try {
        $env:EOI_PG_DSN = $Dsn
        go test -count=1 ./...
        if ($LASTEXITCODE -ne 0) { throw 'go test ./... failed' }
      } finally { Pop-Location }
    }
  }

  Step 'two_instance_start' {
    EnsureDex
    StopPort 18100
    StopPort 18101
    Start-Sleep -Seconds 1
    $p1 = Start-Process -FilePath $Bin -ArgumentList @('serve', '-config', $Config, '-addr', '127.0.0.1:18100', '-tenant-status-ttl', '2s') `
      -WorkingDirectory $Root -RedirectStandardOutput (Join-Path $Artifacts 'p3a-serve-18100.log') `
      -RedirectStandardError (Join-Path $Artifacts 'p3a-serve-18100.err.log') -PassThru
    $p2 = Start-Process -FilePath $Bin -ArgumentList @('serve', '-config', $Config, '-addr', '127.0.0.1:18101', '-tenant-status-ttl', '2s') `
      -WorkingDirectory $Root -RedirectStandardOutput (Join-Path $Artifacts 'p3a-serve-18101.log') `
      -RedirectStandardError (Join-Path $Artifacts 'p3a-serve-18101.err.log') -PassThru
    $script:pids = @($p1.Id, $p2.Id)
    WaitReady 'http://127.0.0.1:18100' 30
    WaitReady 'http://127.0.0.1:18101' 30
    Check 'healthz_18100' ((Invoke-RestMethod 'http://127.0.0.1:18100/healthz' -TimeoutSec 5).status -eq 'ok') 'ok'
    Check 'healthz_18101' ((Invoke-RestMethod 'http://127.0.0.1:18101/healthz' -TimeoutSec 5).status -eq 'ok') 'ok'
    Check 'readyz_18100' ((Invoke-RestMethod 'http://127.0.0.1:18100/readyz' -TimeoutSec 5).status -eq 'ready') 'ok'
    Check 'readyz_18101' ((Invoke-RestMethod 'http://127.0.0.1:18101/readyz' -TimeoutSec 5).status -eq 'ready') 'ok'
  }

  Step 'cache_metrics_warm' {
    $warm1 = HttpAt 'http://127.0.0.1:18100' 'demo' 'GET' '/v1/tenants/demo/model'
    $warm2 = HttpAt 'http://127.0.0.1:18100' 'clinic' 'GET' '/v1/tenants/clinic/model'
    $warm3 = HttpAt 'http://127.0.0.1:18101' 'demo' 'GET' '/v1/tenants/demo/model'
    $warm4 = HttpAt 'http://127.0.0.1:18101' 'clinic' 'GET' '/v1/tenants/clinic/model'
    Check 'cache_warm_status' ($warm1.status -eq 200 -and $warm2.status -eq 200 -and $warm3.status -eq 200 -and $warm4.status -eq 200) @{ i1_demo = $warm1.status; i1_clinic = $warm2.status; i2_demo = $warm3.status; i2_clinic = $warm4.status }
    $m1 = MetricValue 'http://127.0.0.1:18100' 'eoi_tenant_status_cache_entries'
    $m2 = MetricValue 'http://127.0.0.1:18101' 'eoi_tenant_status_cache_entries'
    Check 'cache_metrics_exposed' ($null -ne $m1 -and $null -ne $m2 -and $m1 -ge 2 -and $m2 -ge 2) @{ instance1 = $m1; instance2 = $m2 }
  }

  Step 'pause_propagation' {
    $before1 = HttpAt 'http://127.0.0.1:18100' 'demo' 'GET' '/v1/tenants/demo/model'
    $before2 = HttpAt 'http://127.0.0.1:18101' 'demo' 'GET' '/v1/tenants/demo/model'
    Check 'active_before_pause' ($before1.status -eq 200 -and $before2.status -eq 200) @{ i1 = $before1.status; i2 = $before2.status }
    $suspend = HttpAt 'http://127.0.0.1:18100' 'demo' 'PATCH' '/v1/platform/tenants/demo/status' @{ status = 'suspended' }
    Check 'suspend_status' ($suspend.status -eq 200) $suspend.status
    $ms1 = WaitHttpStatus 'http://127.0.0.1:18100' 403 5000
    $ms2 = WaitHttpStatus 'http://127.0.0.1:18101' 403 5000
    Check 'pause_18100_within_slo' ($ms1 -le 2500) @{ ms = $ms1 }
    Check 'pause_18101_within_slo' ($ms2 -le 2500) @{ ms = $ms2 }
    Check 'pause_still_blocks_audit' ((HttpAt 'http://127.0.0.1:18100' 'demo' 'GET' '/v1/tenants/demo/audit/export?format=csv&limit=2').status -eq 403) '403'
    $script:pause_ms = @{ instance1 = $ms1; instance2 = $ms2 }
  }

  Step 'resume_propagation' {
    $resume = HttpAt 'http://127.0.0.1:18100' 'demo' 'PATCH' '/v1/platform/tenants/demo/status' @{ status = 'active' }
    Check 'resume_status' ($resume.status -eq 200) $resume.status
    $ms1 = WaitHttpStatus 'http://127.0.0.1:18100' 200 5000
    $ms2 = WaitHttpStatus 'http://127.0.0.1:18101' 200 5000
    Check 'resume_18100_within_slo' ($ms1 -le 2500) @{ ms = $ms1 }
    Check 'resume_18101_within_slo' ($ms2 -le 2500) @{ ms = $ms2 }
    $script:resume_ms = @{ instance1 = $ms1; instance2 = $ms2 }
  }

  Step 'cache_invalidation_metrics' {
    $loads1 = MetricValue 'http://127.0.0.1:18100' 'eoi_tenant_status_cache_loads_total'
    $inv1 = MetricValue 'http://127.0.0.1:18100' 'eoi_tenant_status_cache_invalidations_total'
    $loads2 = MetricValue 'http://127.0.0.1:18101' 'eoi_tenant_status_cache_loads_total'
    $inv2 = MetricValue 'http://127.0.0.1:18101' 'eoi_tenant_status_cache_invalidations_total'
    Check 'cache_had_loads_and_invalidations' ($loads1 -ge 1 -and $loads2 -ge 1 -and $inv1 -ge 1 -and $inv2 -ge 1) @{ i1_loads = $loads1; i1_invalidations = $inv1; i2_loads = $loads2; i2_invalidations = $inv2 }
  }

  $report = [ordered]@{
    at = (Get-Date).ToString('o')
    ok = $true
    base_urls = @('http://127.0.0.1:18100', 'http://127.0.0.1:18101')
    steps = $Steps
    checks = $Checks
    propagation = [ordered]@{
      pause_ms = $script:pause_ms
      resume_ms = $script:resume_ms
      ttl_seconds = 2
      slo_ms = 2500
    }
    artifacts = [ordered]@{
      p3a_verification = $ReportPath
      serve_18100 = (Join-Path $Artifacts 'p3a-serve-18100.log')
      serve_18101 = (Join-Path $Artifacts 'p3a-serve-18101.log')
    }
  }
} catch {
  $report = [ordered]@{
    at = (Get-Date).ToString('o')
    ok = $false
    base_urls = @('http://127.0.0.1:18100', 'http://127.0.0.1:18101')
    error = "$_"
    steps = $Steps
    checks = $Checks
  }
} finally {
  foreach ($processId in $script:pids) {
    if ($processId) { Stop-Process -Id $processId -Force -ErrorAction SilentlyContinue }
  }
  # Leave a single healthy instance on the canonical port for subsequent checks.
  $out = Join-Path $Artifacts 'p2-serve.log'
  $err = Join-Path $Artifacts 'p2-serve.err.log'
  StopPort 18100
  Start-Process -FilePath $Bin -ArgumentList @('serve', '-config', $Config, '-addr', '127.0.0.1:18100', '-tenant-status-ttl', '2s') `
    -WorkingDirectory $Root -RedirectStandardOutput $out -RedirectStandardError $err | Out-Null
  $report | ConvertTo-Json -Depth 20 | Set-Content -Encoding utf8 -LiteralPath $ReportPath
  Write-Host "verification -> $ReportPath"
}

if (-not $report.ok) { exit 1 }
Write-Host "verify_p3a ok: $($Steps.Count) steps"
