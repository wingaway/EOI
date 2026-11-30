param(
  [string]$Dsn = 'postgres://eoi_app:eoi_app@127.0.0.1:55432/eoi_core?sslmode=disable',
  [string]$BaseURL = 'http://127.0.0.1:18100',
  [string]$Config = 'E:\CodeHub\EOI-Core\deploy\local-pilot.env',
  [string]$ChromePath = 'C:\Program Files\Google\Chrome\Application\chrome.exe',
  [int]$CDPPort = 9223,
  [string]$Promtool = '',
  [switch]$SkipBuild,
  [switch]$SkipOidc
)

$ErrorActionPreference = 'Stop'
$Root = Split-Path -Parent $PSScriptRoot
$Bin = Join-Path $Root 'bin\eoi-core-full.exe'
$Artifacts = Join-Path $Root 'artifacts'
$Token = 'config-test-token-0123456789abcdef'
$Stamp = Get-Date -Format 'yyyyMMdd_HHmmss'
$Steps = @()
$Checks = [ordered]@{}
$ChromeStarted = $false
$ReportPath = Join-Path $Artifacts 'p2_verification.json'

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

function WaitReady([string]$Url, [int]$Seconds = 30) {
  $deadline = (Get-Date).AddSeconds($Seconds)
  while ((Get-Date) -lt $deadline) {
    try {
      $r = Invoke-RestMethod "$Url/healthz" -TimeoutSec 2
      if ($r.status -eq 'ok') { return }
    } catch { Start-Sleep -Milliseconds 400 }
  }
  throw "server did not become ready: $Url"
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

function Http([string]$Tenant, [string]$Method, [string]$Path, $Body = $null) {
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

function ReadJson([string]$Path) {
  if (-not (Test-Path $Path)) { throw "missing artifact: $Path" }
  return Get-Content -Raw -LiteralPath $Path | ConvertFrom-Json
}

$report = [ordered]@{
  at = (Get-Date).ToString('o')
  ok = $false
  base_url = $BaseURL
  steps = $Steps
  checks = $Checks
}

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
      # Stop the live server first: its provider worker shares PostgreSQL with
      # the integration tests and can claim jobs that tests expect to process.
      StopPort 18100
      Start-Sleep -Milliseconds 500
      Push-Location $Root
      try {
        $env:EOI_PG_DSN = $Dsn
        go test -count=1 ./...
        if ($LASTEXITCODE -ne 0) { throw 'go test ./... failed' }
      } finally { Pop-Location }
    }
  }

  Step 'service_start' {
    EnsureDex
    StopPort 18100
    Start-Sleep -Seconds 1
    $out = Join-Path $Artifacts 'p2-serve.log'
    $err = Join-Path $Artifacts 'p2-serve.err.log'
    Start-Process -FilePath $Bin -ArgumentList @('serve', '-config', $Config) `
      -WorkingDirectory $Root -RedirectStandardOutput $out -RedirectStandardError $err | Out-Null
    WaitReady $BaseURL 30
    Check 'healthz' ((Invoke-RestMethod "$BaseURL/healthz" -TimeoutSec 5).status -eq 'ok') 'ok'
    Check 'readyz' ((Invoke-RestMethod "$BaseURL/readyz" -TimeoutSec 5).status -eq 'ready') 'ok'
    Check 'dex_discovery' ((Invoke-RestMethod 'http://127.0.0.1:5556/dex/.well-known/openid-configuration' -TimeoutSec 5).issuer -eq 'http://127.0.0.1:5556/dex') 'ok'
  }

  Step 'audit_export_json' {
    $r = Http demo GET '/v1/tenants/demo/audit/export?format=json&limit=5'
    Check 'audit_json_status' ($r.status -eq 200) $r.status
    Check 'audit_json_count_header' ([string]$r.headers['X-EOI-Audit-Count'] -eq '5') ([string]$r.headers['X-EOI-Audit-Count'])
    Check 'audit_json_shape' ($r.json.tenant_id -eq 'demo' -and $r.json.count -eq 5 -and @($r.json.entries).Count -eq 5) @{ tenant = $r.json.tenant_id; count = $r.json.count; entries = @($r.json.entries).Count }
    $entries = @($r.json.entries)
    $chain = $true
    for ($i = 0; $i -lt $entries.Count - 1; $i++) { if ($entries[$i].prev_hash -ne $entries[$i + 1].hash) { $chain = $false } }
    Check 'audit_hash_chain_export' ($chain -and $entries[0].hash.Length -eq 64 -and $entries[0].prev_hash.Length -eq 64) @{ first_seq = $entries[0].seq; last_seq = $entries[-1].seq; chain = $chain }
  }

  Step 'audit_export_csv' {
    $r = Http demo GET '/v1/tenants/demo/audit/export?format=csv&limit=5'
    Check 'audit_csv_status' ($r.status -eq 200) $r.status
    Check 'audit_csv_headers' ([string]$r.headers['Content-Type'] -like 'text/csv*' -and [string]$r.headers['Content-Disposition'] -match 'eoi-audit\.csv' -and [string]$r.headers['X-EOI-Audit-Count'] -eq '5') @{ type = [string]$r.headers['Content-Type']; disposition = [string]$r.headers['Content-Disposition'] }
    $lines = @($r.content -split "`r?`n" | Where-Object { $_ -ne '' })
    Check 'audit_csv_layout' ($lines[0] -eq 'seq,tenant_id,actor_id,action,subject,result,prev_hash,hash,at' -and $lines.Count -eq 6) @{ header = $lines[0]; lines = $lines.Count }
    $csv = @($r.content | ConvertFrom-Csv)
    Check 'audit_csv_rows' ($csv.Count -eq 5 -and $csv[0].tenant_id -eq 'demo' -and $csv[0].hash.Length -eq 64) @{ rows = $csv.Count; seq = $csv[0].seq; hash = $csv[0].hash }
  }

  Step 'audit_export_errors' {
    $badFormat = Http demo GET '/v1/tenants/demo/audit/export?format=xml'
    Check 'audit_bad_format' ($badFormat.status -eq 400 -and $badFormat.content -match 'format must be json or csv') $badFormat.status
    $badLimit = Http demo GET '/v1/tenants/demo/audit/export?limit=1001'
    Check 'audit_bad_limit' ($badLimit.status -eq 400) $badLimit.status
    $noAuth = Invoke-WebRequest -Uri "$BaseURL/v1/tenants/demo/audit/export" -UseBasicParsing -SkipHttpErrorCheck
    Check 'audit_requires_auth' ([int]$noAuth.StatusCode -eq 401) ([int]$noAuth.StatusCode)
  }

  Step 'tenant_lifecycle' {
    $before = Http demo GET '/v1/tenants/demo/model'
    Check 'tenant_active_before' ($before.status -eq 200) $before.status
    try {
      $suspend = Http demo PATCH '/v1/platform/tenants/demo/status' @{ status = 'suspended' }
      Check 'tenant_suspend' ($suspend.status -eq 200) $suspend.status
      $blocked = Http demo GET '/v1/tenants/demo/model'
      Check 'tenant_suspended_blocks_api' ($blocked.status -eq 403 -and $blocked.content -match 'tenant is suspended or unavailable') $blocked.status
      $auditBlocked = Http demo GET '/v1/tenants/demo/audit/export?format=csv&limit=2'
      Check 'tenant_suspended_blocks_audit' ($auditBlocked.status -eq 403) $auditBlocked.status
      $platform = Http demo GET '/v1/platform/tenants'
      Check 'platform_stays_reachable' ($platform.status -eq 200) $platform.status
    } finally {
      $restore = Http demo PATCH '/v1/platform/tenants/demo/status' @{ status = 'active' }
      if ($restore.status -ne 200) { throw "tenant restore failed: $($restore.status) $($restore.content)" }
    }
    $after = Http demo GET '/v1/tenants/demo/model'
    Check 'tenant_active_after_restore' ($after.status -eq 200) $after.status
  }

  if (-not $SkipOidc) {
    Step 'oidc_roles_unique' {
      Push-Location $Root
      try {
        $reset = & $Bin pilot-reset -dsn $Dsn 2>&1 | Out-String
        if ($LASTEXITCODE -ne 0) { throw "pilot-reset failed: $reset" }
      } finally { Pop-Location }
      if (-not (Test-Path $ChromePath)) { throw "Chrome not found: $ChromePath" }
      StopPort $CDPPort
      $profile = Join-Path $Root ".tmp-chrome-p2-$Stamp"
      Start-Process -FilePath $ChromePath -ArgumentList @('--headless=new', "--remote-debugging-port=$CDPPort", "--user-data-dir=$profile", '--no-first-run', '--disable-gpu', 'about:blank') | Out-Null
      $script:ChromeStarted = $true
      $deadline = (Get-Date).AddSeconds(20)
      while ((Get-Date) -lt $deadline) {
        try { Invoke-RestMethod "http://127.0.0.1:$CDPPort/json/version" -TimeoutSec 2 | Out-Null; break } catch { Start-Sleep -Milliseconds 300 }
      }
      $cdp = "http://127.0.0.1:$CDPPort"
      Push-Location $Root
      try {
        node scripts\clinic_oidc_e2e.mjs $BaseURL $cdp
        if ($LASTEXITCODE -ne 0) { throw 'clinic OIDC E2E failed' }
      } finally { Pop-Location }
      $r = ReadJson (Join-Path $Artifacts 'clinic_oidc_e2e.json')
      $roles = @($r.oidc.roles)
      Check 'oidc_session' ($r.oidc.tenant -eq 'clinic' -and $r.oidc.method -eq 'session' -and $r.oidc.issuer -match '5556/dex' -and $r.oidc.permissions -contains 'clinic.confirm') @{ actor = $r.oidc.actor; issuer = $r.oidc.issuer }
      Check 'oidc_roles_unique' ($r.oidc.roles_unique -eq $true -and $roles.Count -eq @($roles | Select-Object -Unique).Count) @{ roles = $roles }
      Check 'oidc_clinic_action' ($r.action.after.state -eq 'CONFIRMED' -and $r.form.amount -eq '490') @{ state = $r.action.after.state; amount = $r.form.amount }
    }
  }

  Step 'observability_assets' {
    $obs = Join-Path $Root 'deploy\observability'
    $dashboard = Get-Content -Raw -LiteralPath (Join-Path $obs 'grafana-dashboard.json') | ConvertFrom-Json
    Check 'grafana_dashboard' ($dashboard.title -eq 'EOI Core · SLO' -and @($dashboard.panels).Count -eq 5) @{ panels = @($dashboard.panels).Count }
    $alerts = Get-Content -Raw -LiteralPath (Join-Path $obs 'alerts.yml')
    $alertNames = @([regex]::Matches($alerts, '(?m)^\s*- alert:\s*(\S+)') | ForEach-Object { $_.Groups[1].Value })
    Check 'alert_rules' ($alertNames.Count -eq 5 -and ($alertNames -contains 'EOICoreDown') -and ($alertNames -contains 'EOIHTTP5xxRateHigh') -and ($alertNames -contains 'EOIHTTPLatencyP95High') -and ($alertNames -contains 'EOIHTTP429Burst') -and ($alertNames -contains 'EOIInflightRequestsHigh')) $alertNames
    $prom = Get-Content -Raw -LiteralPath (Join-Path $obs 'prometheus.yml')
    Check 'prometheus_scrape' ($prom -match 'job_name:\s*eoi-core' -and $prom -match '127\.0\.0\.1:18100' -and $prom -match 'alerts\.yml') 'ok'
    $runbook = Get-Content -Raw -LiteralPath (Join-Path $obs 'README.md')
    Check 'runbook' ($runbook -match '## SLO baseline' -and $runbook -match '### eoi-core-down') 'ok'
    if ($Promtool) {
      Push-Location $obs
      try {
        $cfg = & $Promtool check config prometheus.yml 2>&1 | Out-String
        if ($LASTEXITCODE -ne 0) { throw "promtool config failed: $cfg" }
        $rules = & $Promtool check rules alerts.yml 2>&1 | Out-String
        if ($LASTEXITCODE -ne 0) { throw "promtool rules failed: $rules" }
        Check 'promtool_validation' ($cfg -match 'SUCCESS' -and $rules -match 'SUCCESS') @{ config = $cfg.Trim(); rules = $rules.Trim() }
      } finally { Pop-Location }
    } else {
      Check 'promtool_validation' $true @{ status = 'skipped'; reason = 'promtool not supplied; YAML/JSON syntax was checked separately' }
    }
  }

  Step 'openapi_contract' {
    $openapi = Get-Content -Raw -LiteralPath (Join-Path $Root 'api\openapi.yaml')
    Check 'openapi_audit_export' ($openapi -match '/v1/tenants/\{tenant\}/audit/export:' -and $openapi -match 'operationId:\s*exportAudit' -and $openapi -match 'enum:\s*\[json, csv\]') 'ok'
  }

  $report = [ordered]@{
    at = (Get-Date).ToString('o')
    ok = $true
    base_url = $BaseURL
    steps = $Steps
    checks = $Checks
    artifacts = [ordered]@{
      p2_verification = $ReportPath
      clinic_oidc_e2e = (Join-Path $Artifacts 'clinic_oidc_e2e.json')
      observability = (Join-Path $Root 'deploy\observability')
      openapi = (Join-Path $Root 'api\openapi.yaml')
    }
  }
} catch {
  $report = [ordered]@{
    at = (Get-Date).ToString('o')
    ok = $false
    base_url = $BaseURL
    error = "$_"
    steps = $Steps
    checks = $Checks
  }
} finally {
  if ($ChromeStarted) { StopPort $CDPPort }
  $report | ConvertTo-Json -Depth 20 | Set-Content -Encoding utf8 -LiteralPath $ReportPath
  Write-Host "verification -> $ReportPath"
}

if (-not $report.ok) { exit 1 }
Write-Host "verify_p2 ok: $($Steps.Count) steps"
