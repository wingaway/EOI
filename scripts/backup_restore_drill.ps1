param(
  [string]$OwnerDsn = 'postgres://postgres:postgres@127.0.0.1:55432/eoi_core?sslmode=disable',
  [string]$AdminDsn = 'postgres://postgres:postgres@127.0.0.1:55432/postgres?sslmode=disable',
  [string]$PgBin = 'D:\Program Files\PostgreSQL\17\bin',
  [string]$OutDir = (Join-Path $PSScriptRoot '..\backups'),
  [string]$Out = (Join-Path $PSScriptRoot '..\artifacts\backup_restore_drill.json')
)

$ErrorActionPreference = 'Stop'
$stamp = Get-Date -Format 'yyyyMMdd_HHmmss'
& (Join-Path $PSScriptRoot 'backup.ps1') -Dsn $OwnerDsn -OutDir $OutDir -PgDump (Join-Path $PgBin 'pg_dump.exe')
$dump = Get-ChildItem -LiteralPath $OutDir -Filter 'eoi-core-*.dump' | Sort-Object LastWriteTime -Descending | Select-Object -First 1 -ExpandProperty FullName
if (-not $dump -or -not (Test-Path -LiteralPath $dump)) { throw 'backup did not produce a dump file' }

$drillDb = "eoi_restore_drill_$stamp"
$env:PGPASSWORD = 'postgres'
& (Join-Path $PgBin 'dropdb.exe') -h 127.0.0.1 -p 55432 -U postgres --if-exists $drillDb
& (Join-Path $PgBin 'createdb.exe') -h 127.0.0.1 -p 55432 -U postgres $drillDb
$drillDsn = "postgres://postgres:postgres@127.0.0.1:55432/$drillDb`?sslmode=disable"
& (Join-Path $PSScriptRoot 'restore.ps1') -Dsn $drillDsn -Backup $dump -PgRestore (Join-Path $PgBin 'pg_restore.exe')

$counts = & (Join-Path $PgBin 'psql.exe') -h 127.0.0.1 -p 55432 -U postgres -d $drillDb -At -c "SELECT count(*) FROM eoi_core.entity_instance; SELECT count(*) FROM eoi_core.tenant; SELECT count(*) FROM clinic_raw.visits;"
$acl = & (Join-Path $PgBin 'psql.exe') -h 127.0.0.1 -p 55432 -U postgres -d $drillDb -At -c "SELECT has_table_privilege('eoi_app','eoi_core.entity_instance','SELECT'), coalesce(array_to_string(relacl,','),'') FROM pg_class WHERE oid='eoi_core.entity_instance'::regclass;"
$result = [ordered]@{
  dump = $dump
  drill_database = $drillDb
  entity_instances = [int]($counts[0])
  tenants = [int]($counts[1])
  clinic_visits = [int]($counts[2])
  app_select = ($acl -match '^t')
  acl = $acl
  ok = ([int]($counts[0]) -gt 0 -and [int]($counts[1]) -gt 0 -and [int]($counts[2]) -eq 20 -and ($acl -match '^t'))
}
& (Join-Path $PgBin 'dropdb.exe') -h 127.0.0.1 -p 55432 -U postgres --if-exists $drillDb
$result | ConvertTo-Json -Depth 4 | Set-Content -Encoding utf8 -LiteralPath $Out
$result | ConvertTo-Json -Depth 4
if (-not $result.ok) { exit 1 }
