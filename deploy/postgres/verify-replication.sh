#!/usr/bin/env bash
# Check that at least one standby is streaming and replay lag is under the
# configured threshold. Run on the primary (or against PRIMARY_DSN).
set -euo pipefail

PRIMARY_DSN=${PRIMARY_DSN:-}
PGPORT=${PGPORT:-5432}
MAX_LAG_SECONDS=${MAX_LAG_SECONDS:-30}

if [[ $(id -un) == postgres ]]; then
  PG_RUN=()
else
  PG_RUN=(runuser -u postgres --)
fi

if [[ -n "$PRIMARY_DSN" ]]; then
  QUERY=(psql "$PRIMARY_DSN" -v ON_ERROR_STOP=1 -Atc)
else
  QUERY=("${PG_RUN[@]}" psql -p "$PGPORT" -v ON_ERROR_STOP=1 -Atc)
fi

"${QUERY[@]}" "SELECT count(*) FROM pg_stat_replication WHERE state = 'streaming'" | grep -qx '[1-9][0-9]*'
"${QUERY[@]}" "SELECT COALESCE(max(EXTRACT(EPOCH FROM replay_lag)), 0) FROM pg_stat_replication" |
  awk -v max="$MAX_LAG_SECONDS" '{ if ($1 > max) { printf "replay lag %.1fs exceeds %ss\n", $1, max > "/dev/stderr"; exit 1 } }'
echo "replication healthy"
