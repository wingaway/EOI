#!/usr/bin/env bash
# Linux race gate. Run inside the repository on Linux with Go and gcc installed.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
mkdir -p artifacts

echo "linux race gate: $(date -Is)"
go build ./...
go vet ./...
go test -race -count=1 ./... 2>&1 | tee artifacts/linux-race.log
echo "LINUX_RACE_OK $(date -Is) $(go version)" | tee -a artifacts/linux-race.log
