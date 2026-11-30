param(
  [string]$Prometheus = "prometheus",
  [string]$Alertmanager = "alertmanager",
  [int]$PrometheusPort = 9090,
  [int]$AlertmanagerPort = 9093,
  [string]$Grafana = "",
  [int]$GrafanaPort = 3000,
  [string]$Target = "127.0.0.1:18100",
  [switch]$Stop
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$obs = Join-Path $root "deploy\observability"
$artifacts = Join-Path $root "artifacts"
New-Item -ItemType Directory -Force -Path $artifacts | Out-Null
$pidFile = Join-Path $artifacts "p3b_observability_pids.json"

if ($Stop) {
  if (Test-Path $pidFile) {
    $state = Get-Content $pidFile -Raw | ConvertFrom-Json
    foreach ($entry in @($state.processes)) {
      $p = Get-Process -Id $entry.pid -ErrorAction SilentlyContinue
      if ($p) { Stop-Process -Id $entry.pid -Force }
    }
    Remove-Item $pidFile -Force
    Write-Output "observability stopped"
  } else {
    Write-Output "no observability pid file"
  }
  exit 0
}

$promExe = (Get-Command $Prometheus -ErrorAction SilentlyContinue).Source
$alertExe = (Get-Command $Alertmanager -ErrorAction SilentlyContinue).Source
if (-not $promExe) { throw "prometheus binary not found: $Prometheus" }
if (-not $alertExe) { throw "alertmanager binary not found: $Alertmanager" }

$promConfig = Join-Path $obs "prometheus.yml"
$alertConfig = Join-Path $obs "alertmanager.yml"
$rules = Join-Path $obs "alerts.yml"
foreach ($f in @($promConfig, $alertConfig, $rules)) {
  if (-not (Test-Path $f)) { throw "missing config: $f" }
}

# Point Prometheus at the live service without editing the checked-in config.
$rendered = Join-Path $artifacts "prometheus.rendered.yml"
$cfg = (Get-Content $promConfig -Raw).Replace("127.0.0.1:18100", $Target)
$cfg = $cfg.Replace("  - alerts.yml", "  - " + ($rules -replace '\\', '/'))
$cfg | Set-Content $rendered -Encoding utf8

$promLog = Join-Path $artifacts "p3b-prometheus.log"
$promErr = Join-Path $artifacts "p3b-prometheus.err.log"
$alertLog = Join-Path $artifacts "p3b-alertmanager.log"
$alertErr = Join-Path $artifacts "p3b-alertmanager.err.log"

$prom = Start-Process -FilePath $promExe `
  -ArgumentList "--config.file=$rendered", "--web.listen-address=127.0.0.1:$PrometheusPort", "--storage.tsdb.path=$artifacts\prometheus-data", "--web.enable-lifecycle" `
  -WorkingDirectory $root -RedirectStandardOutput $promLog -RedirectStandardError $promErr -PassThru
$alert = Start-Process -FilePath $alertExe `
  -ArgumentList "--config.file=$alertConfig", "--web.listen-address=127.0.0.1:$AlertmanagerPort", "--cluster.listen-address=127.0.0.1:9095", "--storage.path=$artifacts\alertmanager-data" `
  -WorkingDirectory $root -RedirectStandardOutput $alertLog -RedirectStandardError $alertErr -PassThru

$grafanaProc = $null
if ($Grafana) {
  $grafanaExe = $Grafana
  if (Test-Path $Grafana -PathType Container) {
    foreach ($candidate in @("bin\grafana-server.exe", "grafana-server.exe")) {
      $probe = Join-Path $Grafana $candidate
      if (Test-Path $probe) { $grafanaExe = $probe; break }
    }
  }
  if (-not (Test-Path $grafanaExe)) { throw "grafana-server not found: $Grafana" }
  $provisioning = Join-Path $obs "grafana\provisioning"
  if (-not (Test-Path $provisioning)) { throw "missing Grafana provisioning: $provisioning" }
  $grafanaHome = Split-Path -Parent (Split-Path -Parent $grafanaExe)
  $grafanaData = Join-Path $artifacts "grafana-data"
  $grafanaLog = Join-Path $artifacts "p3b-grafana.log"
  $grafanaErr = Join-Path $artifacts "p3b-grafana.err.log"
  New-Item -ItemType Directory -Force -Path (Join-Path $grafanaData "plugins"), (Join-Path $grafanaData "logs") | Out-Null
  $previous = @{
    GF_PATHS_HOME = $env:GF_PATHS_HOME
    GF_PATHS_DATA = $env:GF_PATHS_DATA
    GF_PATHS_PROVISIONING = $env:GF_PATHS_PROVISIONING
    GF_SERVER_HTTP_ADDR = $env:GF_SERVER_HTTP_ADDR
    GF_SERVER_HTTP_PORT = $env:GF_SERVER_HTTP_PORT
    GF_AUTH_ANONYMOUS_ENABLED = $env:GF_AUTH_ANONYMOUS_ENABLED
    GF_USERS_ALLOW_SIGN_UP = $env:GF_USERS_ALLOW_SIGN_UP
  }
  $env:GF_PATHS_HOME = $grafanaHome
  $env:GF_PATHS_DATA = $grafanaData
  $env:GF_PATHS_PROVISIONING = $provisioning
  $env:GF_SERVER_HTTP_ADDR = "127.0.0.1"
  $env:GF_SERVER_HTTP_PORT = "$GrafanaPort"
  $env:GF_AUTH_ANONYMOUS_ENABLED = "true"
  $env:GF_USERS_ALLOW_SIGN_UP = "false"
  $grafanaProc = Start-Process -FilePath $grafanaExe `
    -ArgumentList "--config=$grafanaHome\conf\defaults.ini" `
    -WorkingDirectory $grafanaHome -RedirectStandardOutput $grafanaLog -RedirectStandardError $grafanaErr -PassThru
  foreach ($key in $previous.Keys) {
    if ($null -eq $previous[$key]) { Remove-Item "Env:$key" -ErrorAction SilentlyContinue } else { Set-Item "Env:$key" $previous[$key] }
  }
}

$processes = @(
  [ordered]@{ name = "prometheus"; pid = $prom.Id; port = $PrometheusPort; log = $promLog },
  [ordered]@{ name = "alertmanager"; pid = $alert.Id; port = $AlertmanagerPort; log = $alertLog }
)
if ($grafanaProc) {
  $processes += [ordered]@{ name = "grafana"; pid = $grafanaProc.Id; port = $GrafanaPort; log = $grafanaLog }
}
$state = [ordered]@{
  started_at = (Get-Date).ToUniversalTime().ToString("o")
  target = $Target
  processes = $processes
}
$state | ConvertTo-Json -Depth 5 | Set-Content $pidFile -Encoding utf8
Start-Sleep -Seconds 2
Write-Output "prometheus pid=$($prom.Id) http://127.0.0.1:$PrometheusPort"
Write-Output "alertmanager pid=$($alert.Id) http://127.0.0.1:$AlertmanagerPort"
if ($grafanaProc) { Write-Output "grafana pid=$($grafanaProc.Id) http://127.0.0.1:$GrafanaPort" }
