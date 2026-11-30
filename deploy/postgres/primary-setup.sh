#!/usr/bin/env bash
# Configure a native PostgreSQL primary for streaming replication and WAL
# archiving. Run as root or as the postgres OS user.
set -euo pipefail

PGDATA=${PGDATA:-/var/lib/postgresql/17/main}
PGPORT=${PGPORT:-5432}
ARCHIVE_DIR=${ARCHIVE_DIR:-/var/lib/eoi-core/pg-archive}
REPL_USER=${REPL_USER:-eoi_repl}
REPL_PASSWORD=${REPL_PASSWORD:?set REPL_PASSWORD}
PRIMARY_CIDR=${PRIMARY_CIDR:-127.0.0.1/32}
HBA_FILE=${HBA_FILE:-/etc/postgresql/17/main/pg_hba.conf}

if [[ $(id -un) == postgres ]]; then
  PG_RUN=()
else
  PG_RUN=(runuser -u postgres --)
fi

install -d -o postgres -g postgres -m 0700 "$ARCHIVE_DIR"

"${PG_RUN[@]}" psql -p "$PGPORT" -v ON_ERROR_STOP=1 <<SQL
ALTER SYSTEM SET wal_level = 'replica';
ALTER SYSTEM SET max_wal_senders = 10;
ALTER SYSTEM SET max_replication_slots = 10;
ALTER SYSTEM SET wal_keep_size = '512MB';
ALTER SYSTEM SET archive_mode = 'on';
ALTER SYSTEM SET archive_command = 'test ! -f ${ARCHIVE_DIR}/%f && cp %p ${ARCHIVE_DIR}/%f';
ALTER SYSTEM SET restore_command = 'cp ${ARCHIVE_DIR}/%f %p';
SQL

if ! "${PG_RUN[@]}" psql -p "$PGPORT" -Atc "SELECT 1 FROM pg_roles WHERE rolname = '${REPL_USER}'" | grep -q 1; then
  "${PG_RUN[@]}" psql -p "$PGPORT" -v ON_ERROR_STOP=1 \
    -c "CREATE ROLE ${REPL_USER} WITH REPLICATION LOGIN PASSWORD '${REPL_PASSWORD}'"
else
  "${PG_RUN[@]}" psql -p "$PGPORT" -v ON_ERROR_STOP=1 \
    -c "ALTER ROLE ${REPL_USER} WITH REPLICATION LOGIN PASSWORD '${REPL_PASSWORD}'"
fi

if ! grep -qE "^host[[:space:]]+replication[[:space:]]+${REPL_USER}[[:space:]]" "$HBA_FILE"; then
  printf '\nhost replication %s %s scram-sha-256\n' "$REPL_USER" "$PRIMARY_CIDR" >>"$HBA_FILE"
fi

"${PG_RUN[@]}" psql -p "$PGPORT" -v ON_ERROR_STOP=1 -c "SELECT pg_reload_conf()" >/dev/null
"${PG_RUN[@]}" pg_ctl -D "$PGDATA" -m fast -w restart
"${PG_RUN[@]}" psql -p "$PGPORT" -Atc "SHOW archive_mode; SHOW wal_level"

echo "primary ready: archive=$ARCHIVE_DIR replication_user=$REPL_USER"
