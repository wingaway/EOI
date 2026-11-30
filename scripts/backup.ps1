param(
  [Parameter(Mandatory = $true)][string]$Dsn,
  [string]$OutDir = (Join-Path $PSScriptRoot '..\backups'),
  [string]$PgDump = 'pg_dump',
  [int]$RetainDays = 14
)

$ErrorActionPreference = 'Stop'
New-Item -ItemType Directory -Force -Path $OutDir | Out-Null
$stamp = Get-Date -Format 'yyyyMMdd_HHmmss'
$file = Join-Path $OutDir "eoi-core-$stamp.dump"
# Preserve object ownership and ACLs. The previous --no-owner/--no-acl pair
# silently dropped the grant model that the RLS and least-privilege checks rely on.
& $PgDump --format=custom --dbname $Dsn --file $file
if ($LASTEXITCODE -ne 0) { throw "pg_dump failed with exit code $LASTEXITCODE" }
$hash = Get-FileHash -Algorithm SHA256 -LiteralPath $file
"$($hash.Hash)  $([IO.Path]::GetFileName($file))" | Set-Content -Encoding ascii -LiteralPath "$file.sha256"
Write-Host "backup written: $file"

# Local retention: only remove dumps produced by this script.
$cutoff = (Get-Date).AddDays(-$RetainDays)
Get-ChildItem -LiteralPath $OutDir -Filter 'eoi-core-*.dump' | Where-Object { $_.LastWriteTime -lt $cutoff } | ForEach-Object {
  Remove-Item -LiteralPath $_.FullName -Force
  Remove-Item -LiteralPath ($_.FullName + '.sha256') -Force -ErrorAction SilentlyContinue
  Write-Host "backup pruned: $($_.FullName)"
}
