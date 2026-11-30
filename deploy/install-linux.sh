#!/usr/bin/env bash
# Native Linux installation. Run as root from the repository root.
set -euo pipefail
PREFIX=${PREFIX:-/opt/eoi-core}
STATE=${STATE:-/var/lib/eoi-core}
CONF=${CONF:-/etc/eoi-core}
SERVICE_USER=${SERVICE_USER:-eoi}

if [[ $EUID -ne 0 ]]; then
  echo "run as root" >&2
  exit 1
fi
if [[ ! -x bin/eoi-core ]]; then
  echo "build first: go build -o bin/eoi-core ./cmd/eoi-core" >&2
  exit 1
fi

RELEASE=${RELEASE:-initial-$(date -u +%Y%m%dT%H%M%SZ)}
if [[ ! "$RELEASE" =~ ^[A-Za-z0-9._-]+$ ]]; then
  echo "RELEASE may contain only letters, digits, dot, underscore and hyphen" >&2
  exit 1
fi

id -u "$SERVICE_USER" >/dev/null 2>&1 || useradd --system --home "$STATE" --shell /usr/sbin/nologin "$SERVICE_USER"
install -d -m 0755 "$PREFIX/releases/$RELEASE" "$PREFIX/domainpacks" "$PREFIX/deploy/postgres"
install -d -m 0700 -o "$SERVICE_USER" -g "$SERVICE_USER" "$STATE" "$STATE/kms"
install -d -m 0750 -o root -g "$SERVICE_USER" "$CONF"
install -m 0755 bin/eoi-core "$PREFIX/releases/$RELEASE/eoi-core"
ln -sfn "$PREFIX/releases/$RELEASE" "$PREFIX/current"
install -m 0644 domainpacks/*.json "$PREFIX/domainpacks/"
install -m 0755 deploy/postgres/*.sh "$PREFIX/deploy/postgres/"
install -m 0755 deploy/release-linux.sh "$PREFIX/deploy/release-linux.sh"
if [[ ! -f "$CONF/eoi-core.env" ]]; then
  install -m 0640 -o root -g "$SERVICE_USER" deploy/.env.example "$CONF/eoi-core.env"
  echo "edit $CONF/eoi-core.env before starting the service" >&2
fi
install -m 0644 deploy/systemd/eoi-core.service /etc/systemd/system/eoi-core.service
install -m 0644 deploy/systemd/eoi-provision.service /etc/systemd/system/eoi-provision.service
systemctl daemon-reload
echo "installed release $RELEASE. edit $CONF/eoi-core.env, then:"
echo "  sudo -u $SERVICE_USER $PREFIX/current/eoi-core migrate -dsn <owner-dsn>"
echo "  systemctl enable --now eoi-core"
echo "next releases: VERSION=<version> sudo -E bash $PREFIX/deploy/release-linux.sh"
