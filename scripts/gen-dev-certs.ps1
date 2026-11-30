param(
  [string]$OutDir = (Join-Path $PSScriptRoot '..\deploy\certs'),
  [string]$CommonName = 'localhost'
)

$ErrorActionPreference = 'Stop'
if (-not (Get-Command openssl -ErrorAction SilentlyContinue)) {
  throw 'openssl is required. Install it or provide certificates from your PKI.'
}
New-Item -ItemType Directory -Force -Path $OutDir | Out-Null
$key = Join-Path $OutDir 'privkey.pem'
$cert = Join-Path $OutDir 'fullchain.pem'
& openssl req -x509 -newkey rsa:2048 -nodes -days 365 `
  -keyout $key -out $cert `
  -subj "/CN=$CommonName" `
  -addext "subjectAltName=DNS:$CommonName,IP:127.0.0.1"
& openssl x509 -in $cert -noout -subject -dates
Write-Host "wrote $cert and $key"
