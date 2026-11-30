param(
  [string]$BaseUrl = "http://127.0.0.1:18100",
  [string]$PrometheusUrl = "http://127.0.0.1:9090",
  [string]$AlertmanagerUrl = "http://127.0.0.1:9093",
  [string]$Promtool = "",
  [string]$Amtool = "",
  [string]$ReceiverLog = "",
  [switch]$RequireDrill
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$obs = Join-Path $root "deploy\observability"
$artifacts = Join-Path $root "artifacts"
New-Item -ItemType Directory -Force -Path $artifacts | Out-Null
if ([string]::IsNullOrWhiteSpace($Promtool)) {
  $candidate = Join-Path $root "tools\observability\prometheus-3.5.0.windows-amd64\promtool.exe"
  if (Test-Path $candidate) { $Promtool = $candidate }
}
if ([string]::IsNullOrWhiteSpace($Amtool)) {
  $candidate = Join-Path $root "tools\observability\alertmanager-0.28.1.windows-amd64\amtool.exe"
  if (Test-Path $candidate) { $Amtool = $candidate }
}
if ([string]::IsNullOrWhiteSpace($ReceiverLog)) {
  $ReceiverLog = Join-Path $artifacts "p3b-alert-receiver.jsonl"
}
$report = [ordered]@{
  ok = $true
  checked_at = (Get-Date).ToUniversalTime().ToString("o")
  steps = @()
}

function Add-Step([string]$name, [bool]$passed, [string]$detail) {
  $script:report.steps += [ordered]@{ name = $name; passed = $passed; detail = $detail }
  if (-not $passed) { $script:report.ok = $false }
}

$required = @("prometheus.yml", "alerts.yml", "alertmanager.yml", "grafana-dashboard.json")
foreach ($name in $required) {
  $path = Join-Path $obs $name
  Add-Step "config:$name" (Test-Path $path) $path
}

if ($Promtool -and (Test-Path $Promtool)) {
  $rendered = Join-Path $artifacts "prometheus.rendered.yml"
  $config = if (Test-Path $rendered) { $rendered } else { Join-Path $obs "prometheus.yml" }
  & $Promtool check config $config *> $null
  Add-Step "promtool:config" ($LASTEXITCODE -eq 0) $config
  & $Promtool check rules (Join-Path $obs "alerts.yml") *> $null
  Add-Step "promtool:rules" ($LASTEXITCODE -eq 0) "5 rules expected"
} else {
  Add-Step "promtool:config" $false "promtool not found"
}

if ($Amtool -and (Test-Path $Amtool)) {
  & $Amtool check-config (Join-Path $obs "alertmanager.yml") *> $null
  Add-Step "amtool:config" ($LASTEXITCODE -eq 0) (Join-Path $obs "alertmanager.yml")
} else {
  Add-Step "amtool:config" $false "amtool not found"
}

try {
  $dash = Get-Content (Join-Path $obs "grafana-dashboard.json") -Raw | ConvertFrom-Json
  Add-Step "grafana:dashboard-json" ($null -ne $dash.title) $dash.title
} catch { Add-Step "grafana:dashboard-json" $false $_.Exception.Message }

if (Test-Path $ReceiverLog) {
  $lines = Get-Content $ReceiverLog -Raw
  $hasDrill = $lines -match 'p3b-drill-firing' -and $lines -match 'firing'
  $hasResolved = $lines -match 'p3b-drill-firing' -and $lines -match 'resolved'
  Add-Step "alert:drill-delivery" ($hasDrill -or -not $RequireDrill) "firing=$hasDrill resolved=$hasResolved log=$ReceiverLog"
} else {
  Add-Step "alert:drill-delivery" (-not $RequireDrill) "receiver log not found: $ReceiverLog"
}

try {
  $health = Invoke-RestMethod "$BaseUrl/healthz" -TimeoutSec 5
  Add-Step "service:healthz" ($health.status -eq "ok") ($health | ConvertTo-Json -Compress)
} catch { Add-Step "service:healthz" $false $_.Exception.Message }

try {
  $ready = Invoke-RestMethod "$BaseUrl/readyz" -TimeoutSec 5
  Add-Step "service:readyz" ($ready.status -eq "ready") ($ready | ConvertTo-Json -Compress)
} catch { Add-Step "service:readyz" $false $_.Exception.Message }

try {
  $metrics = (Invoke-WebRequest "$BaseUrl/metrics" -TimeoutSec 10).Content
  $hasEOI = $metrics -match "eoi_http_requests_total|eoi_tenant_status_cache"
  $hasTenant = $metrics -match "eoi_tenant_status_cache_ttl_seconds"
  Add-Step "metrics:eoi" $hasEOI "eoi metrics present=$hasEOI"
  Add-Step "metrics:tenant-status" $hasTenant "tenant cache metric present=$hasTenant"
} catch { Add-Step "metrics:eoi" $false $_.Exception.Message }

try {
  $targets = Invoke-RestMethod "$PrometheusUrl/api/v1/targets?state=active" -TimeoutSec 10
  $up = @($targets.data.activeTargets | Where-Object { $_.health -eq "up" })
  Add-Step "prometheus:targets" ($up.Count -ge 1) "up=$($up.Count) total=$(@($targets.data.activeTargets).Count)"
} catch { Add-Step "prometheus:targets" $false $_.Exception.Message }

try {
  $rules = Invoke-RestMethod "$PrometheusUrl/api/v1/rules?type=alert" -TimeoutSec 10
  $active = @($rules.data.groups | ForEach-Object { $_.rules } | Where-Object { $_.state -eq "firing" })
  Add-Step "prometheus:rules" ($rules.status -eq "success") "groups=$(@($rules.data.groups).Count) firing=$($active.Count)"
} catch { Add-Step "prometheus:rules" $false $_.Exception.Message }

try {
  $am = Invoke-RestMethod "$AlertmanagerUrl/api/v2/status" -TimeoutSec 10
  Add-Step "alertmanager:status" ($null -ne $am) "cluster=$($am.cluster.status)"
} catch { Add-Step "alertmanager:status" $false $_.Exception.Message }

$report | ConvertTo-Json -Depth 6 | Set-Content (Join-Path $artifacts "p3b_verification.json") -Encoding utf8
$report | ConvertTo-Json -Depth 6
if (-not $report.ok) { exit 1 }
