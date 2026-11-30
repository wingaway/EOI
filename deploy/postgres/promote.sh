#!/usr/bin/env bash
# Promote a streaming standby after the primary is declared lost.
# This is deliberately operator-driven: promotion is a state-changing action and
# must be paired with fencing the old primary and moving the service VIP/DNS.
set -euo pipefail

PGDATA=${PGDATA:-/var/lib/postgresql/17/standby}
PGPORT=${PGPORT:-5432}

if [[ $(id -un) == postgres ]]; then
  PG_RUN=()
else
  PG_RUN=(runuser -u postgres --)
fi

"${PG_RUN[@]}" pg_ctl -D "$PGDATA" -w promote
"${PG_RUN[@]}" psql -p "$PGPORT" -Atc "SELECT pg_is_in_recovery()" | grep -qx f
echo "standby promoted; move the application DSN/VIP and restart eoi-core"
