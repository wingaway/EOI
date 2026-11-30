param(
  [string]$Dsn = 'postgres://eoi_app:eoi_app@127.0.0.1:55432/eoi_core?sslmode=disable',
  [string]$OwnerDsn = 'postgres://postgres:postgres@127.0.0.1:55432/eoi_core?sslmode=disable',
  [string]$AdminDsn = 'postgres://postgres:postgres@127.0.0.1:55432/postgres?sslmode=disable',
  [string]$PgBin = 'D:\Program Files\PostgreSQL\17\bin',
  [string]$BaseURL = 'http://127.0.0.1:18100',
  [string]$MainConfig = 'E:\CodeHub\EOI-Core\deploy\local-pilot.env',
  [string]$ChromePath = 'C:\Program Files\Google\Chrome\Application\chrome.exe',
  [int]$CDPPort = 9223,
  [switch]$SkipHA,
  [switch]$SkipBackup
)

$ErrorActionPreference = 'Stop'
$Root = Split-Path -Parent $PSScriptRoot
$Bin = Join-Path $Root 'bin\eoi-core-full.exe'
$Artifacts = Join-Path $Root 'artifacts'
$Psql = Join-Path $PgBin 'psql.exe'
$Token = 'config-test-token-0123456789abcdef'
$Stamp = Get-Date -Format 'yyyyMMdd_HHmmss'
$Steps = @()
$Checks = [ordered]@{}
$Server = $null
$ChromeStarted = $false
$DexStarted = $false
$ReportPath = Join-Path $Artifacts 'verification.json'
$report = [ordered]@{ at = (Get-Date).ToString('o'); ok = $false; base_url = $BaseURL; steps = $Steps; checks = $Checks }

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
  foreach ($id in ($owners | Where-Object { $_ } | Select-Object -Unique)) {
    Stop-Process -Id $id -Force -ErrorAction SilentlyContinue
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

function StartMain {
  if (PortOpen 18100) { return }
  $out = Join-Path $Artifacts 'serve.log'
  $err = Join-Path $Artifacts 'serve.err.log'
  $script:Server = Start-Process -FilePath $Bin -ArgumentList @('serve', '-config', $MainConfig) `
    -WorkingDirectory $Root -RedirectStandardOutput $out -RedirectStandardError $err -PassThru
  WaitReady $BaseURL 30
}

function EnsureDex {
  if (PortOpen 5556) { return }
  $dex = Join-Path $Root 'tools\bin\dex.exe'
  if (-not (Test-Path $dex)) { throw "Dex binary missing: $dex" }
  Start-Process -FilePath $dex -ArgumentList @('serve', (Join-Path $Root 'deploy\oidc\dex-config.yaml')) `
    -WorkingDirectory $Root -RedirectStandardOutput (Join-Path $Artifacts 'dex.log') `
    -RedirectStandardError (Join-Path $Artifacts 'dex.err.log') | Out-Null
  $script:DexStarted = $true
  $deadline = (Get-Date).AddSeconds(20)
  while ((Get-Date) -lt $deadline) {
    try {
      Invoke-RestMethod 'http://127.0.0.1:5556/dex/.well-known/openid-configuration' -TimeoutSec 2 | Out-Null
      return
    } catch { Start-Sleep -Milliseconds 500 }
  }
  throw 'Dex did not become ready on 5556'
}

function Api([string]$Tenant, [string]$Method, [string]$Path, $Body = $null) {
  $headers = @{ 'X-Tenant-ID' = $Tenant; Authorization = "Bearer $Token" }
  $uri = "$BaseURL$Path"
  if ($null -eq $Body) { return Invoke-RestMethod -Uri $uri -Method $Method -Headers $headers }
  $headers['Content-Type'] = 'application/json'
  return Invoke-RestMethod -Uri $uri -Method $Method -Headers $headers -Body ($Body | ConvertTo-Json -Depth 20 -Compress)
}

function PageIds([string]$Tenant, [string]$Type, [int]$PageSize) {
  $ids = @()
  $cursor = ''
  for ($page = 0; $page -lt 30; $page++) {
    $suffix = "&paged=1&limit=$PageSize"
    if ($cursor) { $suffix += "&page_token=$([uri]::EscapeDataString($cursor))" }
    $r = Api $Tenant GET "/v1/tenants/$Tenant/entities?entity_type=$Type$suffix"
    foreach ($e in @($r.entities)) { $ids += $e.id }
    $cursor = [string]$r.next_page_token
    if (-not $cursor) { break }
  }
  return $ids
}

function ReadJson([string]$Path) {
  if (-not (Test-Path $Path)) { throw "missing artifact: $Path" }
  return Get-Content -Raw -LiteralPath $Path | ConvertFrom-Json
}

try {
  Step 'build' {
    StopPort 18100
    StopPort 18101
    Start-Sleep -Seconds 2
    Push-Location $Root
    try {
      go build ./...
      if ($LASTEXITCODE -ne 0) { throw 'go build failed' }
      go build -o $Bin ./cmd/eoi-core
      if ($LASTEXITCODE -ne 0) { throw 'binary build failed' }
    } finally { Pop-Location }
  }

  Step 'vet' {
    Push-Location $Root
    try { go vet ./...; if ($LASTEXITCODE -ne 0) { throw 'go vet failed' } } finally { Pop-Location }
  }

  Step 'go_test_all' {
    Push-Location $Root
    try {
      $env:EOI_PG_DSN = $Dsn
      go test -count=1 ./...
      if ($LASTEXITCODE -ne 0) { throw 'go test ./... failed' }
    } finally { Pop-Location }
  }

  Step 'demo_reset' {
    $out = & $Bin demo-reset -dsn $Dsn 2>&1 | Out-String
    if ($LASTEXITCODE -ne 0) { throw "demo-reset failed: $out" }
    Check 'demo_reset_output' ($out -match '"workspaces":\s*8' -and $out -match '"version":\s*"1\.2\.0"') $out.Trim()
  }

  Step 'pilot_reset' {
    $out = & $Bin pilot-reset -dsn $Dsn 2>&1 | Out-String
    if ($LASTEXITCODE -ne 0) { throw "pilot-reset failed: $out" }
    Check 'pilot_reset_output' ($out -match '"visits":\s*20' -and $out -match '"approval":\s*"approved"') $out.Trim()
  }

  Step 'enterprise_plan' {
    $sql = @"
UPDATE eoi_core.tenant_plan SET plan_code='enterprise', execution_quota=-1, rate_limit=200, rate_burst=400, updated_at=now() WHERE tenant_id IN ('demo','clinic');
UPDATE eoi_core.platform_directory SET plan_code='enterprise', updated_at=now() WHERE tenant_id IN ('demo','clinic');
SELECT tenant_id || ':' || plan_code || ':' || rate_limit || ':' || rate_burst FROM eoi_core.tenant_plan WHERE tenant_id IN ('demo','clinic') ORDER BY tenant_id;
"@
    $out = & $Psql $OwnerDsn -v ON_ERROR_STOP=1 -At -c $sql 2>&1 | Out-String
    if ($LASTEXITCODE -ne 0) { throw "plan update failed: $out" }
    Check 'pilot_rate_plan' ($out -match 'demo:enterprise:200:400' -and $out -match 'clinic:enterprise:200:400') $out.Trim()
  }

  Step 'service_start' {
    EnsureDex
    StartMain
    Check 'healthz' ((Invoke-RestMethod "$BaseURL/healthz" -TimeoutSec 5).status -eq 'ok') 'ok'
    Check 'dex_discovery' ((Invoke-RestMethod 'http://127.0.0.1:5556/dex/.well-known/openid-configuration').issuer -eq 'http://127.0.0.1:5556/dex') 'ok'
  }

  Step 'api_demo_and_pilot' {
    $model = Api demo GET '/v1/tenants/demo/model'
    $entities = @($model.workspaces | ForEach-Object { $_.entity } | Select-Object -Unique)
    Check 'demo_eight_distinct_workspaces' ($model.workspaces.Count -eq 8 -and $entities.Count -eq 8) @{ workspaces = $model.workspaces.Count; entities = $entities }
    $clinicModel = Api clinic GET '/v1/tenants/clinic/model'
    $visits = Api clinic GET '/v1/tenants/clinic/entities?entity_type=ClinicVisit&limit=100'
    Check 'clinic_pilot_model' ($clinicModel.id -eq 'clinic_pilot' -and $clinicModel.workspaces.Count -eq 1 -and $clinicModel.workspaces[0].id -eq 'clinic-ops' -and $visits.entities.Count -eq 20) @{ model = $clinicModel.id; workspaces = $clinicModel.workspaces.Count; visits = $visits.entities.Count }

    $clinicIds = @(PageIds clinic ClinicVisit 3)
    $teamIds = @(PageIds demo TeamTask 1)
    Check 'keyset_pagination' ($clinicIds.Count -eq 20 -and @($clinicIds | Select-Object -Unique).Count -eq 20 -and $teamIds.Count -eq 3 -and @($teamIds | Select-Object -Unique).Count -eq 3) @{ clinic = $clinicIds.Count; clinic_unique = @($clinicIds | Select-Object -Unique).Count; team = $teamIds.Count; team_unique = @($teamIds | Select-Object -Unique).Count }

    $headers = @{ 'X-Tenant-ID' = 'demo'; Authorization = "Bearer $Token" }
    $response = Invoke-WebRequest "$BaseURL/v1/tenants/demo/model" -Headers $headers -UseBasicParsing
    $trace = [string]$response.Headers['X-Request-ID']
    Check 'request_id_header' (-not [string]::IsNullOrWhiteSpace($trace)) $trace
  }

  Step 'api_full_check' {
    & (Join-Path $Root 'scripts\api_full_check.ps1') -BaseURL $BaseURL -OutFile (Join-Path $Artifacts 'api_full_check.json')
    if ($LASTEXITCODE -ne 0) { throw 'api_full_check failed' }
    $r = ReadJson (Join-Path $Artifacts 'api_full_check.json')
    Check 'api_full_check_json' ($r.ok -eq $true) $r.checks.Keys
  }

  Step 'ui_demo_e2e' {
    if (-not (Test-Path $ChromePath)) { throw "Chrome not found: $ChromePath" }
    StopPort $CDPPort
    $profile = Join-Path $Root ".tmp-chrome-p0p1-$Stamp"
    Start-Process -FilePath $ChromePath -ArgumentList @('--headless=new', "--remote-debugging-port=$CDPPort", "--user-data-dir=$profile", '--no-first-run', '--disable-gpu', 'about:blank') | Out-Null
    $script:ChromeStarted = $true
    $deadline = (Get-Date).AddSeconds(20)
    while ((Get-Date) -lt $deadline) {
      try { Invoke-RestMethod "http://127.0.0.1:$CDPPort/json/version" | Out-Null; break } catch { Start-Sleep -Milliseconds 300 }
    }
    $env:EOI_CDP = "http://127.0.0.1:$CDPPort"
    Push-Location $Root
    try {
      node scripts\ui_full_e2e.mjs $BaseURL demo $Token
      if ($LASTEXITCODE -ne 0) { throw 'UI E2E failed' }
    } finally { Pop-Location }
    $r = ReadJson (Join-Path $Artifacts 'ui_full_e2e.json')
    Check 'ui_demo_e2e_json' ($r.distinctEntities.Count -eq 8 -and $r.executed.Count -eq 8 -and $r.screenshots.Count -eq 10 -and $r.form.owner -eq 'ui-e2e-owner') @{ distinct = $r.distinctEntities.Count; executed = $r.executed.Count; screenshots = $r.screenshots.Count; form = $r.form.owner }
  }

  Step 'oidc_clinic_e2e' {
    $env:EOI_CDP = "http://127.0.0.1:$CDPPort"
    Push-Location $Root
    try {
      node scripts\clinic_oidc_e2e.mjs $BaseURL "http://127.0.0.1:$CDPPort"
      if ($LASTEXITCODE -ne 0) { throw 'clinic OIDC E2E failed' }
    } finally { Pop-Location }
    $r = ReadJson (Join-Path $Artifacts 'clinic_oidc_e2e.json')
    Check 'oidc_clinic_json' ($r.oidc.tenant -eq 'clinic' -and $r.oidc.method -eq 'session' -and $r.oidc.issuer -match '5556/dex' -and $r.oidc.permissions -contains 'clinic.confirm' -and $r.action.after.state -eq 'CONFIRMED' -and $r.form.amount -eq '490') @{ actor = $r.oidc.actor; state = $r.action.after.state; form = $r.form.amount; screenshots = $r.screenshots.Count }
  }

  Step 'observability_load' {
    Push-Location $Root
    try {
      node scripts\load_test.mjs $BaseURL 600 24
      if ($LASTEXITCODE -ne 0) { throw 'load test failed' }
    } finally { Pop-Location }
    $r = ReadJson (Join-Path $Artifacts 'load_test.json')
    Check 'load_json' ($r.ok -eq $true -and $r.failures -eq 0 -and $r.rate_limited -eq 0 -and $r.latencies.p95_ms -lt 750) @{ rps = $r.requests_per_second; p95 = $r.latencies.p95_ms; paging = $r.paging.ok }
    $metrics = (Invoke-WebRequest "$BaseURL/metrics" -UseBasicParsing).Content
    $routeLines = @($metrics -split "`n" | Where-Object { $_ -match '^eoi_http_requests_total' })
    $routeLabels = @([regex]::Matches($metrics, 'route="([^"]+)"') | ForEach-Object { $_.Groups[1].Value } | Select-Object -Unique)
    Check 'metrics_bounded_labels' ($routeLabels.Count -le 40 -and -not ($routeLabels -match '/tenants/(demo|clinic)') -and ($metrics -match 'eoi_http_request_duration_seconds_bucket')) @{ route_series = $routeLines.Count; route_templates = $routeLabels.Count }
    $log = (Get-Content (Join-Path $Artifacts 'serve.err.log') -Tail 300) -join "`n"
    Check 'structured_request_log' ($log -match '"event":"http_request"' -and $log -match '"trace_id"') 'ok'
  }

  Step 'security_review' {
    & (Join-Path $Root 'scripts\security_review.ps1')
    if ($LASTEXITCODE -ne 0) { throw 'security review failed' }
    $r = ReadJson (Join-Path $Artifacts 'security_review.json')
    Check 'security_review_json' ($r.ok -eq $true -and $r.connector_encrypted -eq $true -and $r.connector_ciphertext -match 'local:v1:' -and $r.write_denied -eq $true -and $r.rls_demo_to_clinic -eq 0 -and $r.rls_clinic_to_demo -eq 0 -and $r.read_role_restricted -eq $true) @{ ciphertext = 'local:v1'; hits = $r.secret_scan_hits.Count }
  }

  if (-not $SkipBackup) {
    Step 'backup_daily' {
      & (Join-Path $Root 'scripts\backup_daily.ps1') -OwnerDsn $OwnerDsn -PgDump (Join-Path $PgBin 'pg_dump.exe')
      if ($LASTEXITCODE -ne 0) { throw 'daily backup failed' }
      $latest = Get-ChildItem (Join-Path $Root 'backups') -Filter 'eoi-core-*.dump' | Sort-Object LastWriteTime -Descending | Select-Object -First 1
      Check 'daily_backup_file' ($null -ne $latest -and $latest.Length -gt 50000) @{ file = $latest.Name; bytes = $latest.Length }
      $task = Get-ScheduledTask -TaskName 'EOI-Core-Backup' -ErrorAction SilentlyContinue
      Check 'backup_scheduled' ($null -ne $task -and $task.State -eq 'Ready') @{ state = if ($task) { $task.State } else { 'missing' } }
    }

    Step 'backup_restore_drill' {
      & (Join-Path $Root 'scripts\backup_restore_drill.ps1') -PgBin $PgBin
      if ($LASTEXITCODE -ne 0) { throw 'backup restore drill failed' }
      $r = ReadJson (Join-Path $Artifacts 'backup_restore_drill.json')
      Check 'backup_restore_json' ($r.ok -eq $true -and $r.entity_instances -gt 0 -and $r.clinic_visits -eq 20 -and $r.app_select -eq $true) @{ entities = $r.entity_instances; tenants = $r.tenants; visits = $r.clinic_visits; acl = $r.acl }
    }
  }

  if (-not $SkipHA) {
    Step 'ha_failover_drill' {
      $env:EOI_PG_BIN = $PgBin
      & python (Join-Path $Root 'scripts\ha_failover_drill.py')
      if ($LASTEXITCODE -ne 0) { throw 'HA drill failed' }
      $r = ReadJson (Join-Path $Artifacts 'ha_failover_drill.json')
      Check 'ha_failover_json' ($r.ok -eq $true -and $r.replicated_after -eq 5 -and $r.rows_after_promote -eq 5 -and $r.in_recovery_after_promote -eq 'f') @{ failover_ms = $r.timings.failover_ms; replicated = $r.replicated_after }
    }
  }

  $report = [ordered]@{
    at = (Get-Date).ToString('o')
    ok = $true
    base_url = $BaseURL
    steps = $Steps
    checks = $Checks
    artifacts = [ordered]@{
      verification = $ReportPath
      api_full_check = (Join-Path $Artifacts 'api_full_check.json')
      ui_full_e2e = (Join-Path $Artifacts 'ui_full_e2e.json')
      clinic_oidc_e2e = (Join-Path $Artifacts 'clinic_oidc_e2e.json')
      load_test = (Join-Path $Artifacts 'load_test.json')
      security_review = (Join-Path $Artifacts 'security_review.json')
      backup_restore_drill = (Join-Path $Artifacts 'backup_restore_drill.json')
      ha_failover_drill = (Join-Path $Artifacts 'ha_failover_drill.json')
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
Write-Host "verify_p0_p1 ok: $($Steps.Count) steps"
