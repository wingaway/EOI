param(
  [string]$BaseURL = 'http://127.0.0.1:18100',
  [string]$Tenant = 'demo',
  [string]$Token = 'config-test-token-0123456789abcdef',
  [string]$OutFile = 'artifacts/api_full_check.json'
)

$ErrorActionPreference = 'Stop'
$headers = @{
  'X-Tenant-ID' = $Tenant
  Authorization = "Bearer $Token"
  'Content-Type' = 'application/json'
}
$report = [ordered]@{ at = (Get-Date).ToString('o'); base_url = $BaseURL; tenant = $Tenant; checks = [ordered]@{} }

function InvokeAPI([string]$method, [string]$path, $body = $null) {
  $uri = "$BaseURL$path"
  if ($null -eq $body) {
    return Invoke-RestMethod -Uri $uri -Method $method -Headers $headers
  }
  return Invoke-RestMethod -Uri $uri -Method $method -Headers $headers -Body ($body | ConvertTo-Json -Depth 20 -Compress)
}

function Assert([string]$name, [bool]$ok, $detail) {
  $report.checks[$name] = [ordered]@{ ok = $ok; detail = $detail }
  if (-not $ok) { throw "$name failed: $($detail | ConvertTo-Json -Depth 10 -Compress)" }
  Write-Host "ok  $name"
}

$model = InvokeAPI 'GET' "/v1/tenants/$Tenant/model"
Assert 'active_model' ($model.id -eq 'sales_order' -and $model.version -eq '1.2.0' -and $model.workspaces.Count -eq 8) @{ id = $model.id; version = $model.version; workspaces = $model.workspaces.Count }

$entities = InvokeAPI 'GET' "/v1/tenants/$Tenant/entities?entity_type=SalesOrder&limit=100"
Assert 'entity_list' ($entities.entities.Count -eq 3) @{ count = $entities.entities.Count }

$schema = InvokeAPI 'GET' "/v1/tenants/$Tenant/workspaces/exec/schema"
$types = @($schema.sections | ForEach-Object { $_.type })
Assert 'workspace_schema_v2' ($schema.kind -eq 'executive' -and $types -contains 'list' -and $types -contains 'detail' -and $types -contains 'form' -and $types -contains 'actions') $types

$compile = InvokeAPI 'POST' "/v1/tenants/$Tenant/model-compile" @{ package = (Get-Content (Join-Path (Split-Path -Parent $PSScriptRoot) 'domainpacks\sales_order.json') -Raw | ConvertFrom-Json) }
Assert 'model_compile_v2' ($compile.compilation.stages.Count -eq 3 -and $compile.compatibility.compatible -eq $false) @{ stages = $compile.compilation.stages; compatible = $compile.compatibility.compatible }

$portfolio = InvokeAPI 'GET' "/v1/tenants/$Tenant/capabilities/portfolio"
Assert 'capability_portfolio' ($portfolio.bindings.Count -ge 4 -and $portfolio.gaps.Count -eq 0) @{ bindings = $portfolio.bindings.Count; gaps = $portfolio.gaps }

$lineage = InvokeAPI 'GET' "/v1/tenants/$Tenant/data/lineage"
Assert 'data_lineage' ($lineage.nodes.Count -ge 6 -and $lineage.edges.Count -ge 6) @{ nodes = $lineage.nodes.Count; edges = $lineage.edges.Count }

$sim = InvokeAPI 'POST' "/v1/tenants/$Tenant/policies/simulate" @{ permission = 'data.read'; resource = 'contract:sales_orders'; risk = 'R1'; data_classes = @('internal'); environment = 'business' }
Assert 'policy_simulate' ($sim.decision.allowed -eq $true) $sim.decision

$approvalID = "verify-approval-$([DateTime]::UtcNow.Ticks)"
InvokeAPI 'POST' "/v1/tenants/$Tenant/approvals" @{ id = $approvalID; subject = 'SalesOrder/SO-1001'; permission = 'sales_order.confirm'; approver_id = 'pending'; approved = $false } | Out-Null
$decision = InvokeAPI 'POST' "/v1/tenants/$Tenant/approvals/$approvalID/decide" @{ approved = $false; approver_id = 'verify-approver' }
$approvals = InvokeAPI 'GET' "/v1/tenants/$Tenant/approvals"
$row = @($approvals.approvals | Where-Object { $_.id -eq $approvalID })[0]
Assert 'approval_queue' ($decision.status -eq 'rejected' -and $row.status -eq 'rejected') @{ decision = $decision; row = $row }

$run = InvokeAPI 'POST' "/v1/tenants/$Tenant/agents/analyst/runs" @{ goal = 'verify local tool gateway' }
$tool = InvokeAPI 'POST' "/v1/tenants/$Tenant/agent-runs/$($run.run_id)/tools/fixture.read" @{ arguments = @{ name = 'sales_orders' } }
$finish = InvokeAPI 'POST' "/v1/tenants/$Tenant/agent-runs/$($run.run_id)/finish" @{ status = 'completed' }
Assert 'agent_tool_gateway' ($tool.output.bytes -gt 0 -and $finish.status -eq 'completed') @{ run = $run.run_id; bytes = $tool.output.bytes; status = $finish.status }

$report.ok = $true
$report | ConvertTo-Json -Depth 20 | Set-Content -Encoding utf8 -LiteralPath $OutFile
Write-Host "api full check ok -> $OutFile"
