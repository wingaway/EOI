param(
  [string]$BaseUrl = "http://127.0.0.1:18100",
  [string]$SecondUrl = "http://127.0.0.1:18101",
  [string]$Token = "config-test-token-0123456789abcdef",
  [string]$Tenant = "demo",
  [string]$ClinicTenant = "clinic",
  [string]$Psql = "D:\Program Files\PostgreSQL\17\bin\psql.exe",
  [string]$OwnerDsn = "postgres://postgres:postgres@127.0.0.1:55432/eoi_core?sslmode=disable",
  [string]$AppDsn = "postgres://eoi_app:eoi_app@127.0.0.1:55432/eoi_core?sslmode=disable"
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
$Artifacts = Join-Path $Root "artifacts"
New-Item -ItemType Directory -Force -Path $Artifacts | Out-Null
$Steps = @()
$Checks = [ordered]@{}
$ReportPath = Join-Path $Artifacts "p7_verification.json"
$Stamp = Get-Date -Format "yyyyMMddHHmmss"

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
  $text = if ($Detail -is [string]) { $Detail } else { try { $Detail | ConvertTo-Json -Depth 8 -Compress } catch { "$Detail" } }
  if ($null -eq $text) { $text = "" }
  if ($text.Length -gt 1200) { $text = $text.Substring(0, 1200) + "...[truncated]" }
  $script:Checks[$Name] = [ordered]@{ ok = $Ok; detail = $text }
  if (-not $Ok) { throw "$Name failed: $text" }
  Write-Host "check $Name"
}

function HttpAt([string]$Base, [string]$Method, [string]$Path, $Body = $null, [string]$AsTenant = $Tenant) {
  $headers = @{ Authorization = "Bearer $Token"; "X-Tenant-ID" = $AsTenant }
  $uri = "$Base$Path"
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

function Sql([string]$Dsn, [string]$Query, [string]$Separator = "|") {
  $out = & $Psql $Dsn -t -A -F $Separator -c $Query 2>&1
  if ($LASTEXITCODE -ne 0) { throw "psql failed: $out" }
  return ($out -join "`n").Trim()
}

$report = [ordered]@{
  at = (Get-Date).ToString("o")
  ok = $false
  service_pid = $null
  second_pid = $null
  steps = $Steps
  checks = $Checks
}

try {
  Step "service_health" {
    $primary = HttpAt $BaseUrl "GET" "/healthz"
    $second = HttpAt $SecondUrl "GET" "/healthz"
    Check "primary_health" ($primary.status -eq 200 -and $primary.json.status -eq "ok") $primary.status
    Check "second_instance_health" ($second.status -eq 200 -and $second.json.status -eq "ok") $second.status
  }

  Step "organization_tree_persisted" {
    $nodes = HttpAt $BaseUrl "GET" "/v1/tenants/$Tenant/organizations"
    $ids = @($nodes.json.nodes | ForEach-Object { $_.id })
    Check "organization_nodes_returned" ($nodes.status -eq 200 -and $ids -contains "p5-root" -and $ids -contains "p5-branch") ($ids -join ",")
    $model = HttpAt $BaseUrl "GET" "/v1/tenants/$Tenant/organizations/p5-branch/model"
    Check "model_inheritance_from_persisted_tree" ($model.status -eq 200 -and $model.json.model_package_id -eq "clinic-core" -and $model.json.inherited_from -eq "p5-root") $model.json
    $scope = HttpAt $BaseUrl "GET" "/v1/tenants/$Tenant/organizations/p5-branch/scope"
    Check "capability_scope_from_persisted_tree" ($scope.status -eq 200 -and @($scope.json.capabilities) -contains "sales.confirm") $scope.json.capabilities
    $rows = Sql $OwnerDsn "SELECT count(*) FROM eoi_core.organization_node WHERE tenant_id='$Tenant';"
    Check "organization_rows_in_pg" ($rows -eq "3") "org_rows=$rows"
  }

  Step "device_registry_persisted" {
    $devices = HttpAt $BaseUrl "GET" "/v1/tenants/$Tenant/devices"
    $ids = @($devices.json.devices | ForEach-Object { $_.id })
    Check "device_rows_returned" ($devices.status -eq 200 -and $ids -contains "p5-edge" -and $ids -contains "p5-edge-2") ($ids -join ",")
    $edge = @($devices.json.devices | Where-Object { $_.id -eq "p5-edge" })[0]
    Check "trusted_device_state_persisted" ($edge.trusted -eq $true -and $edge.status -eq "online" -and $null -ne $edge.last_heartbeat) $edge
    $rows = Sql $OwnerDsn "SELECT count(*) FROM eoi_core.device_registry WHERE tenant_id='$Tenant';"
    Check "device_rows_in_pg" ($rows -eq "2") "device_rows=$rows"
  }

  Step "capability_network_persisted" {
    $demo = HttpAt $BaseUrl "GET" "/v1/tenants/$Tenant/capability-network"
    $demoIds = @($demo.json.offers | ForEach-Object { $_.id })
    Check "owner_offer_visible" ($demo.status -eq 200 -and $demoIds -contains "p5-offer-sales") ($demoIds -join ",")
    Check "shared_offer_visible_to_demo" ($demoIds -contains "p5-offer-clinic") ($demoIds -join ",")
    $clinic = HttpAt $BaseUrl "GET" "/v1/tenants/$ClinicTenant/capability-network" $null $ClinicTenant
    $clinicIds = @($clinic.json.offers | ForEach-Object { $_.id })
    Check "shared_offer_visible_to_clinic" ($clinic.status -eq 200 -and $clinicIds -contains "p5-offer-sales") ($clinicIds -join ",")
    $offer = HttpAt $BaseUrl "GET" "/v1/tenants/$ClinicTenant/capability-network/offers/p5-offer-sales" $null $ClinicTenant
    Check "shared_offer_get_authorized" ($offer.status -eq 200 -and $offer.json.capability -eq "sales.confirm") $offer.status
    $rows = Sql $OwnerDsn "SELECT (SELECT count(*) FROM eoi_core.capability_network_offer)||'|'||(SELECT count(*) FROM eoi_core.capability_network_share);"
    Check "network_rows_in_pg" ($rows -match "^2\|2$") "offer|share=$rows"
  }

  Step "multi_instance_consistency" {
    $nodeID = "p5-cross-$Stamp"
    $created = HttpAt $SecondUrl "POST" "/v1/tenants/$Tenant/organizations" @{ id = $nodeID; name = "P5 Cross Instance"; parent_id = "p5-root" }
    Check "write_on_second_instance" ($created.status -eq 201 -and $created.json.id -eq $nodeID) $created.status
    $seen = HttpAt $BaseUrl "GET" "/v1/tenants/$Tenant/organizations/$nodeID"
    Check "read_on_first_instance" ($seen.status -eq 200 -and $seen.json.id -eq $nodeID) $seen.status
    $deleted = HttpAt $SecondUrl "DELETE" "/v1/tenants/$Tenant/organizations/$nodeID"
    Check "delete_on_second_instance" ($deleted.status -eq 200) $deleted.status
    $gone = HttpAt $BaseUrl "GET" "/v1/tenants/$Tenant/organizations/$nodeID"
    Check "delete_visible_on_first_instance" ($gone.status -eq 404) $gone.status
  }

  Step "tenant_rls_isolation" {
    $rows = Sql $AppDsn "BEGIN; SELECT eoi_core.set_tenant('$ClinicTenant'); SELECT (SELECT count(*) FROM eoi_core.organization_node)||'|'||(SELECT count(*) FROM eoi_core.device_registry); COMMIT;"
    Check "rls_hides_demo_p5_rows_from_clinic" (($rows -split "`n") -contains "0|0") $rows
  }

  $report.ok = $true
  $report.checks = $Checks
  $report.steps = $Steps
  $report.service_pid = [int](Get-Content (Join-Path $Artifacts "p6-service.pid"))
  if (Test-Path (Join-Path $Artifacts "p5-second.pid")) {
    $report.second_pid = [int](Get-Content (Join-Path $Artifacts "p5-second.pid"))
  }
  $report | ConvertTo-Json -Depth 12 | Set-Content $ReportPath
  Write-Host ("{`"ok`":true,`"steps`":$($Steps.Count),`"checks`":$($Checks.Count),`"report`":`"$ReportPath`"}")
  Write-Host "verification report: $ReportPath"
  exit 0
} catch {
  $report.ok = $false
  $report.error = "$_"
  $report.checks = $Checks
  $report.steps = $Steps
  if (Test-Path (Join-Path $Artifacts "p6-service.pid")) {
    $report.service_pid = [int](Get-Content (Join-Path $Artifacts "p6-service.pid"))
  }
  $report | ConvertTo-Json -Depth 12 | Set-Content $ReportPath
  Write-Host ($report | ConvertTo-Json -Depth 10 -Compress)
  Write-Error $_
  exit 1
}
