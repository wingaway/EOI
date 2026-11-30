#!/usr/bin/env bash
# Take a physical base backup. WAL is already archived continuously by
# primary-setup.sh, so base backup + archive is the PITR recovery set.
set -euo pipefail

BACKUP_ROOT=${BACKUP_ROOT:-/var/backups/eoi-core}
STAMP=$(date -u +%Y%m%dT%H%M%SZ)
DEST=${DEST:-$BACKUP_ROOT/base-$STAMP}
PRIMARY_HOST=${PRIMARY_HOST:-127.0.0.1}
PRIMARY_PORT=${PRIMARY_PORT:-5432}
BACKUP_USER=${BACKUP_USER:-postgres}
BACKUP_PASSWORD=${BACKUP_PASSWORD:-}

install -d -o postgres -g postgres -m 0700 "$BACKUP_ROOT" "$DEST"
if [[ $(id -un) == postgres ]]; then
  PG_RUN=()
else
  PG_RUN=(runuser -u postgres --)
fi
"${PG_RUN[@]}" env PGPASSWORD="$BACKUP_PASSWORD" pg_basebackup \
  -h "$PRIMARY_HOST" -p "$PRIMARY_PORT" -U "$BACKUP_USER" \
  -D "$DEST" -X stream -c fast -P

printf 'backup=%s\ncreated_at=%s\n' "$DEST" "$STAMP" >"$DEST/BACKUP_MANIFEST"
echo "$DEST"
