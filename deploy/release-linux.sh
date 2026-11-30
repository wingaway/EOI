#!/usr/bin/env bash
# Versioned native release with health-gated rollback. Run as root from the
# repository root after `go build -o bin/eoi-core ./cmd/eoi-core` and after
# applying any required migrations.
set -euo pipefail

PREFIX=${PREFIX:-/opt/eoi-core}
SERVICE=${SERVICE:-eoi-core}
VERSION=${VERSION:-$(date -u +%Y%m%dT%H%M%SZ)}
BINARY=${BINARY:-bin/eoi-core}
HEALTH_URL=${HEALTH_URL:-http://127.0.0.1:8099/readyz}
HEALTH_ATTEMPTS=${HEALTH_ATTEMPTS:-30}
KEEP=${KEEP:-5}

if [[ $EUID -ne 0 ]]; then
  echo "run as root" >&2
  exit 1
fi
if [[ ! "$VERSION" =~ ^[A-Za-z0-9._-]+$ ]]; then
  echo "VERSION may contain only letters, digits, dot, underscore and hyphen" >&2
  exit 1
fi
if [[ ! -x "$BINARY" ]]; then
  echo "binary not executable: $BINARY" >&2
  exit 1
fi
if [[ ! -L "$PREFIX/current" && ! -d "$PREFIX/current" ]]; then
  echo "no current release at $PREFIX/current; run deploy/install-linux.sh first" >&2
  exit 1
fi

RELEASE_DIR="$PREFIX/releases/$VERSION"
PREVIOUS=$(readlink -f "$PREFIX/current" || true)
install -d -m 0755 "$PREFIX/releases" "$RELEASE_DIR"
install -m 0755 "$BINARY" "$RELEASE_DIR/eoi-core"
ln -sfn "$RELEASE_DIR" "$PREFIX/current"

echo "restarting $SERVICE with release $VERSION"
systemctl restart "$SERVICE"

healthy=0
for ((i = 1; i <= HEALTH_ATTEMPTS; i++)); do
  if curl -fsS --max-time 2 "$HEALTH_URL" >/dev/null 2>&1; then
    healthy=1
    break
  fi
  sleep 1
done

if [[ "$healthy" -ne 1 ]]; then
  echo "release $VERSION failed health check; rolling back to ${PREVIOUS:-none}" >&2
  if [[ -n "$PREVIOUS" && -d "$PREVIOUS" ]]; then
    ln -sfn "$PREVIOUS" "$PREFIX/current"
    systemctl restart "$SERVICE" || true
    for ((i = 1; i <= HEALTH_ATTEMPTS; i++)); do
      if curl -fsS --max-time 2 "$HEALTH_URL" >/dev/null 2>&1; then
        echo "rollback healthy; service is on $PREVIOUS" >&2
        break
      fi
      sleep 1
    done
  else
    echo "no previous release available; manual recovery required" >&2
  fi
  exit 1
fi

echo "release $VERSION is healthy"
if [[ "$KEEP" =~ ^[0-9]+$ && "$KEEP" -gt 0 ]]; then
  mapfile -t releases < <(find "$PREFIX/releases" -mindepth 1 -maxdepth 1 -type d -printf '%T@ %p\n' 2>/dev/null | sort -nr | cut -d' ' -f2-)
  current=$(readlink -f "$PREFIX/current" || true)
  for ((i = KEEP; i < ${#releases[@]}; i++)); do
    [[ "${releases[i]}" == "$current" ]] && continue
    rm -rf -- "${releases[i]}"
  done
fi
