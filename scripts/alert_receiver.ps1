param(
  [string]$Listen = "http://127.0.0.1:9094/eoi-alerts/",
  [string]$LogPath = ""
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
if ([string]::IsNullOrWhiteSpace($LogPath)) {
  $LogPath = Join-Path $root "artifacts\p3b-alert-receiver.jsonl"
}
New-Item -ItemType Directory -Force -Path (Split-Path -Parent $LogPath) | Out-Null
$listener = New-Object System.Net.HttpListener
$listener.Prefixes.Add($Listen)
$listener.Start()
Write-Output "alert receiver listening on $Listen"

try {
  while ($listener.IsListening) {
    $context = $listener.GetContext()
    $body = ""
    if ($context.Request.HasEntityBody) {
      $reader = New-Object System.IO.StreamReader($context.Request.InputStream)
      $body = $reader.ReadToEnd()
      $reader.Close()
    }
    $record = [ordered]@{
      at = (Get-Date).ToUniversalTime().ToString("o")
      method = $context.Request.HttpMethod
      path = $context.Request.Url.AbsolutePath
      body = $body
    }
    ($record | ConvertTo-Json -Compress) | Add-Content -LiteralPath $LogPath -Encoding utf8
    $context.Response.StatusCode = 200
    $context.Response.ContentType = "application/json"
    $bytes = [Text.Encoding]::UTF8.GetBytes('{"status":"received"}')
    $context.Response.OutputStream.Write($bytes, 0, $bytes.Length)
    $context.Response.Close()
  }
} finally {
  $listener.Stop()
  $listener.Close()
}
