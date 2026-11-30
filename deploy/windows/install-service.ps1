param(
  [Parameter(Mandatory = $true)][string]$Nssm,
  [string]$ServiceName = "EOI-Core",
  [string]$Binary = (Join-Path $PSScriptRoot "..\..\bin\eoi-core.exe"),
  [string]$Config = (Join-Path $env:ProgramData "EOI\eoi-core.env"),
  [string]$LogDir = (Join-Path $env:ProgramData "EOI\logs")
)

$ErrorActionPreference = "Stop"
if (-not ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
  throw "Run this script from an elevated PowerShell session."
}
if (-not (Test-Path -LiteralPath $Nssm)) { throw "nssm.exe not found: $Nssm" }
if (-not (Test-Path -LiteralPath $Binary)) { throw "eoi-core.exe not found: $Binary; build with: go build -o bin\eoi-core.exe ./cmd/eoi-core" }
if (-not (Test-Path -LiteralPath $Config)) { throw "config file not found: $Config; copy deploy\.env.example and edit it" }
New-Item -ItemType Directory -Force -Path $LogDir | Out-Null

& $Nssm status $ServiceName *> $null
if ($LASTEXITCODE -eq 0) {
  Write-Host "service $ServiceName already exists; run uninstall-service.ps1 first"
  exit 1
}

& $Nssm install $ServiceName $Binary
& $Nssm set $ServiceName AppParameters "serve -config `"$Config`""
& $Nssm set $ServiceName AppDirectory (Split-Path -Parent $Binary)
& $Nssm set $ServiceName AppStdout (Join-Path $LogDir "eoi-core.out.log")
& $Nssm set $ServiceName AppStderr (Join-Path $LogDir "eoi-core.err.log")
& $Nssm set $ServiceName AppRotateFiles 1
& $Nssm set $ServiceName AppRotateOnline 1
& $Nssm set $ServiceName Start SERVICE_AUTO_START
& $Nssm set $ServiceName AppStopMethodConsole 15000
& $Nssm start $ServiceName
& $Nssm status $ServiceName
