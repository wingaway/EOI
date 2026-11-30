param(
  [string]$PgBin = 'D:\Program Files\PostgreSQL\17\bin',
  [int]$PrimaryPort = 55440,
  [int]$StandbyPort = 55441
)

$ErrorActionPreference = 'Stop'
$env:EOI_PG_BIN = $PgBin
$env:EOI_HA_PRIMARY_PORT = "$PrimaryPort"
$env:EOI_HA_STANDBY_PORT = "$StandbyPort"
& python (Join-Path $PSScriptRoot 'ha_failover_drill.py')
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
