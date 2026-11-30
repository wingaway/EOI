param(
  [Parameter(Mandatory = $true)][string]$Dsn,
  [Parameter(Mandatory = $true)][string]$Backup,
  [string]$PgRestore = 'pg_restore'
)

$ErrorActionPreference = 'Stop'
if (-not (Test-Path -LiteralPath $Backup)) { throw "backup not found: $Backup" }
& $PgRestore --dbname $Dsn --exit-on-error $Backup
if ($LASTEXITCODE -ne 0) { throw "pg_restore failed with exit code $LASTEXITCODE" }
Write-Host "restore completed into the target database (owners and ACLs preserved)"
