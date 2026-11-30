param(
  [Parameter(Mandatory = $true)][string]$Nssm,
  [string]$ServiceName = "EOI-Core"
)

$ErrorActionPreference = "Stop"
if (-not ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
  throw "Run this script from an elevated PowerShell session."
}
& $Nssm stop $ServiceName *> $null
& $Nssm remove $ServiceName confirm
