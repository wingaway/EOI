param(
  [string]$AppDsn = 'postgres://eoi_app:eoi_app@127.0.0.1:55432/eoi_core?sslmode=disable',
  [string]$PgBin = 'D:\Program Files\PostgreSQL\17\bin',
  [string]$Out = (Join-Path $PSScriptRoot '..\artifacts\security_review.json')
)

$ErrorActionPreference = 'Stop'
$psql = Join-Path $PgBin 'psql.exe'
function Sql([string]$dsn, [string]$sql) {
  $out = & $psql $dsn -At -v ON_ERROR_STOP=1 -c $sql 2>&1
  return [ordered]@{ code = $LASTEXITCODE; output = ($out -join "`n") }
}

$cipher = Sql $AppDsn "SET app.tenant_id='clinic'; SELECT tenant_id || '|' || connector_id || '|' || coalesce(auth_ciphertext,'') FROM eoi_core.data_connector WHERE connector_id='clinic-pg';"
$cipherRows = (($cipher.output -split "`n") | Where-Object { $_ -match '\|clinic-pg\|' } | Select-Object -Last 1)
$plaintextLeak = ($cipherRows -match 'clinic_reader|pilot-password|password')
$cipherLooksEncrypted = ($cipherRows -match 'v1:|enc:|cipher') -and -not $plaintextLeak

$role = Sql $AppDsn "SELECT rolname || '|' || rolcanlogin || '|' || rolcreatedb || '|' || rolsuper FROM pg_roles WHERE rolname='clinic_reader';"
$roleAttrs = (($role.output -split "`n") | Where-Object { $_ -match '^clinic_reader\|' } | Select-Object -Last 1)
$roleReadonly = ($roleAttrs -match '^clinic_reader\|true\|false\|false$')

$writeAttempt = Sql 'postgres://clinic_reader:clinic_reader@127.0.0.1:55432/eoi_core?sslmode=disable' "INSERT INTO clinic_raw.visits (visit_id, patient_id, clinic_id, appointment_at, treatment, amount, status) VALUES ('V-SEC','P-SEC','C-SEC',now(),'security-review',1,'scheduled');"
$writeDenied = ($writeAttempt.code -ne 0) -and ($writeAttempt.output -match 'permission denied')

$rlsDemo = Sql $AppDsn "SET app.tenant_id='demo'; SELECT count(*) FROM eoi_core.entity_instance WHERE tenant_id='clinic';"
$rlsClinic = Sql $AppDsn "SET app.tenant_id='clinic'; SELECT count(*) FROM eoi_core.entity_instance WHERE tenant_id='demo';"
$rlsDemoCount = [int](($rlsDemo.output.Trim() -split "`n")[-1])
$rlsClinicCount = [int](($rlsClinic.output.Trim() -split "`n")[-1])
$rlsIsolated = ($rlsDemoCount -eq 0 -and $rlsClinicCount -eq 0)

$secretScan = & git -C (Join-Path $PSScriptRoot '..') grep -n -E '(BEGIN PRIVATE KEY|AKIA[0-9A-Z]{16}|sk_live_|ghp_[A-Za-z0-9]{36})' -- ':!artifacts' ':!backups' 2>$null
$secretHits = @($secretScan | Where-Object { $_ -and $_.Trim() -ne '' })

$result = [ordered]@{
  connector_ciphertext = $cipherRows
  connector_encrypted = $cipherLooksEncrypted
  read_role = $roleAttrs
  read_role_restricted = $roleReadonly
  write_denied = $writeDenied
  write_error = $writeAttempt.output
  rls_demo_to_clinic = $rlsDemoCount
  rls_clinic_to_demo = $rlsClinicCount
  rls_isolated = $rlsIsolated
  secret_scan_hits = $secretHits
  ok = ($cipherLooksEncrypted -and $roleReadonly -and $writeDenied -and $rlsIsolated -and $secretHits.Count -eq 0)
}
$result | ConvertTo-Json -Depth 5 | Set-Content -Encoding utf8 -LiteralPath $Out
$result | ConvertTo-Json -Depth 5
if (-not $result.ok) { exit 1 }
exit 0
