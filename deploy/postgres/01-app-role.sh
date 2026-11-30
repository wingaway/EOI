#!/bin/sh
set -eu

: "${POSTGRES_APP_PASSWORD:?POSTGRES_APP_PASSWORD is required}"
: "${POSTGRES_DB:=eoi_core}"
: "${POSTGRES_USER:=postgres}"

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
  -c "CREATE ROLE eoi_app LOGIN PASSWORD '${POSTGRES_APP_PASSWORD}'" || true

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
  -c "ALTER ROLE eoi_app WITH LOGIN PASSWORD '${POSTGRES_APP_PASSWORD}'"

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
  -c "GRANT CONNECT ON DATABASE \"${POSTGRES_DB}\" TO eoi_app"

echo "eoi_app role ready"
