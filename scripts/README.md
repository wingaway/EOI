# Verification scripts

- `gen-dev-certs.ps1` — generate a local TLS certificate for `deploy/certs`.
- `backup.ps1` — `pg_dump` custom-format backup plus SHA-256.
- `restore.ps1` — `pg_restore` into an empty database; run `eoi-core migrate`
  afterwards to restore app-role grants.
- `ui_smoke.mjs` — headless Chrome CDP smoke test: connect, load a model and
  entity, issue a grant, execute a command, and capture workspace/result/audit
  screenshots.

The UI smoke test expects Chrome/Chromium with remote debugging:

```powershell
& "C:\Program Files\Google\Chrome\Application\chrome.exe" `
  --headless=new --remote-debugging-port=9222 `
  --user-data-dir="$env:TEMP\eoi-chrome-profile" about:blank
node scripts/ui_smoke.mjs http://127.0.0.1:8099 demo <token> <entity-id>
```

It requires Node 22+ for the built-in `WebSocket` client.
