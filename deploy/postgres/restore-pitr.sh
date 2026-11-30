#!/usr/bin/env bash
# Restore a base backup and replay archived WAL to a point in time.
# Never run this against the live primary data directory. Use a separate
# PGDATA and port, verify, then switch the application DSN.
set -euo pipefail

BASE_BACKUP=${BASE_BACKUP:?set BASE_BACKUP to a backup-base.sh output directory}
TARGET_TIME=${TARGET_TIME:?set TARGET_TIME as 'YYYY-MM-DD HH:MM:SS+00'}
RESTORE_DATA=${RESTORE_DATA:-/var/lib/postgresql/17/restore}
ARCHIVE_DIR=${ARCHIVE_DIR:-/var/lib/eoi-core/pg-archive}
RESTORE_PORT=${RESTORE_PORT:-5433}
PGDATA=$RESTORE_DATA

if [[ -d "$RESTORE_DATA" ]] && [[ -n $(ls -A "$RESTORE_DATA" 2>/dev/null) ]]; then
  echo "$RESTORE_DATA is not empty; choose a fresh directory" >&2
  exit 1
fi
install -d -o postgres -g postgres -m 0700 "$RESTORE_DATA"
cp -a "$BASE_BACKUP/." "$RESTORE_DATA/"
chown -R postgres:postgres "$RESTORE_DATA"
rm -f "$RESTORE_DATA/recovery.signal" "$RESTORE_DATA/standby.signal"

cat >>"$RESTORE_DATA/postgresql.auto.conf" <<EOF
restore_command = 'cp ${ARCHIVE_DIR}/%f %p'
recovery_target_time = '${TARGET_TIME}'
recovery_target_action = 'promote'
port = ${RESTORE_PORT}
EOF
touch "$RESTORE_DATA/recovery.signal"
chown postgres:postgres "$RESTORE_DATA/postgresql.auto.conf" "$RESTORE_DATA/recovery.signal"

if [[ $(id -un) == postgres ]]; then
  PG_RUN=()
else
  PG_RUN=(runuser -u postgres --)
fi
"${PG_RUN[@]}" pg_ctl -D "$PGDATA" -w start
"${PG_RUN[@]}" psql -p "$RESTORE_PORT" -Atc "SELECT pg_is_in_recovery(), pg_last_wal_replay_lsn()"
echo "restored to $TARGET_TIME on port $RESTORE_PORT; validate data before cutover"
