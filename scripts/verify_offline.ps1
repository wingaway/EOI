param(
  [string]$Dsn = 'postgres://eoi_app:eoi_app@127.0.0.1:55432/eoi_core?sslmode=disable',
  [string]$OwnerDsn = 'postgres://postgres:postgres@127.0.0.1:55432/eoi_core?sslmode=disable',
  [string]$AdminDsn = 'postgres://postgres:postgres@127.0.0.1:55432/postgres?sslmode=disable',
  [string]$PgBin = 'D:\Program Files\PostgreSQL\17\bin',
  [int]$Port = 18102,
  [int]$CDPPort = 9223,
  [string]$ChromePath = 'C:\Program Files\Google\Chrome\Application\chrome.exe',
  [switch]$SkipUI,
  [switch]$SkipBackup,
  [switch]$SkipLinuxRace
)

$ErrorActionPreference = 'Stop'
$Root = Split-Path -Parent $PSScriptRoot
$Bin = Join-Path $Root 'bin\eoi-core-full.exe'
$Artifacts = Join-Path $Root 'artifacts'
$Psql = Join-Path $PgBin 'psql.exe'
$Stamp = Get-Date -Format 'yyyyMMdd_HHmmss'
$BaseURL = "http://127.0.0.1:$Port"
$Token = 'config-test-token-0123456789abcdef'
$Steps = @()
$Server = $null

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

function PgExec([string]$ConnectDsn, [string]$Sql) {
  $out = & $Psql $ConnectDsn -v ON_ERROR_STOP=1 -t -A -c $Sql 2>&1
  if ($LASTEXITCODE -ne 0) { throw "psql failed: $out" }
  return ($out | Out-String).Trim()
}

function NewTempDb([string]$Name) {
  PgExec $AdminDsn "DROP DATABASE IF EXISTS $Name WITH (FORCE)" | Out-Null
  PgExec $AdminDsn "CREATE DATABASE $Name" | Out-Null
}

function WithDatabase([string]$Template, [string]$Name) {
  return [regex]::Replace($Template, '/[^/?]+(\?|$)', "/$Name`$1")
}

function WaitReady([string]$Url, [int]$Seconds = 20) {
  $deadline = (Get-Date).AddSeconds($Seconds)
  while ((Get-Date) -lt $deadline) {
    try {
      $r = Invoke-RestMethod "$Url/healthz" -TimeoutSec 2
      if ($r.status -eq 'ok') { return }
    } catch { Start-Sleep -Milliseconds 400 }
  }
  throw "server did not become ready: $Url"
}

function StartEOI([string]$ConnectDsn, [int]$ListenPort, [string]$Tag) {
  $out = Join-Path $Root ".tmp-$Tag.out"
  $err = Join-Path $Root ".tmp-$Tag.err"
  $proc = Start-Process -FilePath $Bin -ArgumentList @(
    'serve', '-addr', "127.0.0.1:$ListenPort", '-dsn', $ConnectDsn,
    '-auth', 'static', '-token', $Token, '-actor', 'config-operator',
    '-roles', 'admin', '-tenants', 'demo'
  ) -RedirectStandardOutput $out -RedirectStandardError $err -PassThru
  try { WaitReady "http://127.0.0.1:$ListenPort" } catch {
    if (-not $proc.HasExited) { Stop-Process -Id $proc.Id -Force }
    throw "$Tag server failed to start: $(Get-Content $err -Raw -ErrorAction SilentlyContinue)"
  }
  return $proc
}

function StopPort([int]$ListenPort) {
  $p = (Get-NetTCPConnection -LocalPort $ListenPort -State Listen -ErrorAction SilentlyContinue).OwningProcess
  if ($p) { Stop-Process -Id $p -Force -ErrorAction SilentlyContinue }
}

try {
  Step 'build' {
    StopPort 18100
    StopPort 18101
    StopPort $Port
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

  Step 'go_test' {
    Push-Location $Root
    try {
      $env:EOI_PG_DSN = $Dsn
      go test -count=1 ./...
      if ($LASTEXITCODE -ne 0) { throw 'go test failed' }
    } finally { Pop-Location }
  }

  Step 'rls_matrix' {
    Push-Location $Root
    try {
      $env:EOI_PG_DSN = $Dsn
      go test -count=1 ./internal/pg -run TestFullRLSMatrix -v
      if ($LASTEXITCODE -ne 0) { throw 'RLS matrix failed' }
    } finally { Pop-Location }
  }

  Step 'domain_packs' {
    Push-Location $Root
    try {
      $env:EOI_PG_DSN = $Dsn
      go test -count=1 ./internal/pg -run TestThreeDomainPacksThroughFullEOI -v
      if ($LASTEXITCODE -ne 0) { throw 'three-domain acceptance failed' }
    } finally { Pop-Location }
  }

  Step 'migration_replay' {
    $db = "eoi_verify_replay_$Stamp"
    NewTempDb $db
    $replayDsn = WithDatabase $OwnerDsn $db
    & $Bin migrate -dsn $replayDsn -replay
    if ($LASTEXITCODE -ne 0) { throw 'migration replay failed' }
    $tables = [int](PgExec $replayDsn "select count(*) from information_schema.tables where table_schema in ('eoi_auth','eoi_core')")
    if ($tables -lt 40) { throw "replay created only $tables tables" }
    & $Bin migrate -dsn $replayDsn -rollback
    if ($LASTEXITCODE -ne 0) { throw 'migration rollback failed' }
    $left = [int](PgExec $replayDsn "select count(*) from information_schema.tables where table_schema in ('eoi_auth','eoi_core')")
    if ($left -ne 0) { throw "rollback left $left tables" }
    & $Bin migrate -dsn $replayDsn
    if ($LASTEXITCODE -ne 0) { throw 'migration re-apply failed' }
    PgExec $AdminDsn "DROP DATABASE IF EXISTS $db WITH (FORCE)" | Out-Null
  }

  if (-not $SkipBackup) {
    Step 'backup_restore' {
      & (Join-Path $Root 'scripts\backup.ps1') -Dsn $OwnerDsn -OutDir (Join-Path $Artifacts 'backups') -PgDump (Join-Path $PgBin 'pg_dump.exe')
      $dump = (Get-ChildItem (Join-Path $Artifacts 'backups') -Filter '*.dump' | Sort-Object LastWriteTime -Descending | Select-Object -First 1).FullName
      if (-not $dump) { throw 'backup file not found' }
      $shaFile = "$dump.sha256"
      if (Test-Path $shaFile) {
        $expected = ((Get-Content $shaFile -Raw).Trim() -split ' ')[0]
        $actual = (Get-FileHash -Algorithm SHA256 -LiteralPath $dump).Hash
        if ($expected -ne $actual) { throw 'backup checksum mismatch' }
      }
      $db = "eoi_verify_restore_$Stamp"
      NewTempDb $db
      & (Join-Path $Root 'scripts\restore.ps1') -Dsn (WithDatabase $OwnerDsn $db) -Backup $dump -PgRestore (Join-Path $PgBin 'pg_restore.exe')
      $models = [int](PgExec (WithDatabase $OwnerDsn $db) "select count(*) from eoi_core.model_release_event")
      if ($models -le 0) { throw 'restored database has no model release history' }
      $restorePort = $Port + 1
      $proc = StartEOI (WithDatabase $Dsn $db) $restorePort "verify-restore"
      try {
        $h = @{ 'X-Tenant-ID' = 'demo'; Authorization = "Bearer $Token" }
        $model = Invoke-RestMethod "http://127.0.0.1:$restorePort/v1/tenants/demo/model" -Headers $h
        $entities = Invoke-RestMethod "http://127.0.0.1:$restorePort/v1/tenants/demo/entities?entity_type=SalesOrder" -Headers $h
        if ($model.id -ne 'sales_order' -or $model.workspaces.Count -ne 8 -or $entities.entities.Count -ne 3) {
          throw "restored EOI mismatch: model=$($model.id) workspaces=$($model.workspaces.Count) entities=$($entities.entities.Count)"
        }
      } finally {
        if (-not $proc.HasExited) { Stop-Process -Id $proc.Id -Force }
        StopPort $restorePort
        PgExec $AdminDsn "DROP DATABASE IF EXISTS $db WITH (FORCE)" | Out-Null
      }
    }
  }

  Step 'demo_reset' {
    & $Bin demo-reset -dsn $Dsn
    if ($LASTEXITCODE -ne 0) { throw 'demo-reset failed' }
  }

  Step 'api_full' {
    StopPort $Port
    $script:Server = StartEOI $Dsn $Port "verify-api"
    Push-Location $Root
    try {
      & (Join-Path $Root 'scripts\api_full_check.ps1') -BaseURL $BaseURL -OutFile (Join-Path $Artifacts 'api_full_check.json')
    } finally { Pop-Location }
  }

  if (-not $SkipUI) {
    Step 'ui_e2e' {
      if (-not (Test-Path $ChromePath)) { throw "Chrome not found: $ChromePath" }
      StopPort $CDPPort
      $profile = Join-Path $Root ".tmp-chrome-verify-$Stamp"
      Start-Process -FilePath $ChromePath -ArgumentList @('--headless=new', "--remote-debugging-port=$CDPPort", "--user-data-dir=$profile", 'about:blank') | Out-Null
      $deadline = (Get-Date).AddSeconds(15)
      while ((Get-Date) -lt $deadline) {
        try { if (Invoke-RestMethod "http://127.0.0.1:$CDPPort/json/version") { break } } catch { Start-Sleep -Milliseconds 300 }
      }
      Push-Location $Root
      try {
        $env:EOI_CDP = "http://127.0.0.1:$CDPPort"
        node scripts/ui_full_e2e.mjs $BaseURL demo $Token
        if ($LASTEXITCODE -ne 0) { throw 'UI E2E failed' }
      } finally { Pop-Location }
      StopPort $CDPPort
    }
  }

  if (-not $SkipLinuxRace) {
    Step 'linux_race' {
      $log = Join-Path $Artifacts 'linux-race.log'
      if (-not (Test-Path $log)) { throw 'linux-race.log missing; run scripts/verify_offline_linux.sh on Linux' }
      $raw = Get-Content $log -Raw
      if ($raw -notmatch 'LINUX_RACE_OK') { throw 'linux race report has no LINUX_RACE_OK marker' }
      if ($raw -match '--- FAIL|WARNING: DATA RACE') { throw 'linux race report contains failure or data race' }
    }
  }

  $report = [ordered]@{
    at = (Get-Date).ToString('o')
    ok = $true
    dsn = $Dsn
    steps = $Steps
  }
  $report | ConvertTo-Json -Depth 10 | Set-Content -Encoding utf8 -LiteralPath (Join-Path $Artifacts 'verify_offline.json')
  Write-Host "verify_offline ok: $($Steps.Count) gates"
} finally {
  if ($script:Server -and -not $script:Server.HasExited) { Stop-Process -Id $script:Server.Id -Force -ErrorAction SilentlyContinue }
  StopPort $Port
  StopPort $CDPPort
}
