#!/usr/bin/env bash
# Build a streaming standby with pg_basebackup -R. The target data directory
# must not exist or must be empty. Run as root or as the postgres OS user.
set -euo pipefail

PRIMARY_HOST=${PRIMARY_HOST:?set PRIMARY_HOST}
PRIMARY_PORT=${PRIMARY_PORT:-5432}
REPL_USER=${REPL_USER:-eoi_repl}
REPL_PASSWORD=${REPL_PASSWORD:?set REPL_PASSWORD}
PGDATA=${PGDATA:-/var/lib/postgresql/17/standby}
STANDBY_PORT=${STANDBY_PORT:-5432}

if [[ $(id -un) == postgres ]]; then
  PG_RUN=()
else
  PG_RUN=(runuser -u postgres --)
fi

if [[ -d "$PGDATA" ]] && [[ -n $(ls -A "$PGDATA" 2>/dev/null) ]]; then
  echo "$PGDATA is not empty" >&2
  exit 1
fi
install -d -o postgres -g postgres -m 0700 "$PGDATA"

export PGPASSWORD=$REPL_PASSWORD
"${PG_RUN[@]}" env PGPASSWORD="$REPL_PASSWORD" pg_basebackup \
  -h "$PRIMARY_HOST" -p "$PRIMARY_PORT" -U "$REPL_USER" \
  -D "$PGDATA" -R -X stream -c fast -P

cat >>"$PGDATA/postgresql.auto.conf" <<EOF
port = ${STANDBY_PORT}
hot_standby = on
EOF
chown postgres:postgres "$PGDATA/postgresql.auto.conf"

echo "standby data ready at $PGDATA"
echo "start with: pg_ctl -D $PGDATA -w start"
echo "verify with: deploy/postgres/verify-replication.sh"
