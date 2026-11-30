param(
  [string]$OwnerDsn = 'postgres://postgres:postgres@127.0.0.1:55432/eoi_core?sslmode=disable',
  [string]$PgDump = 'D:\Program Files\PostgreSQL\17\bin\pg_dump.exe',
  [string]$OutDir = (Join-Path $PSScriptRoot '..\backups'),
  [string]$Log = (Join-Path $PSScriptRoot '..\artifacts\backup_daily.log')
)

$ErrorActionPreference = 'Stop'
$dir = Split-Path -Parent $Log
New-Item -ItemType Directory -Force -Path $dir | Out-Null
try {
  & (Join-Path $PSScriptRoot 'backup.ps1') -Dsn $OwnerDsn -OutDir $OutDir -PgDump $PgDump
  "$(Get-Date -Format o) backup ok" | Add-Content -Encoding utf8 -LiteralPath $Log
} catch {
  "$(Get-Date -Format o) backup failed: $($_.Exception.Message)" | Add-Content -Encoding utf8 -LiteralPath $Log
  throw
}
