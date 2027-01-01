#!/usr/bin/env bash
# migrate-local.sh: apply the pending shared/db migrations to the running
# compose Postgres, with the tool the cluster uses (golang-migrate in the
# recess-db-migrate image, built from shared/db). Usage: make migrate
#
# The compose init path runs the *.up.sql files once, on an empty volume, and
# since 997_record_migrations.sh it records the newest version in
# schema_migrations. A volume created before that has the schema but no
# history. For it this script finds which version the schema is at (below),
# marks that version as applied (migrate force, the same step as the
# migrator's INIT_FORCE_VERSION) and then runs `migrate up`. A second run has
# nothing pending.
#
# Finding the version of a database without history: the migrations are
# applied one at a time to a throwaway Postgres, and the schema after each one
# is compared with the live schema (pg_dump --schema-only). The newest
# version whose schema equals the live one is the baseline. No match (the
# live schema was edited by hand) stops with an error; set BASELINE=<version>
# to force a choice.
#
# The migrations run as the postgres superuser, like the init scripts, so the
# objects keep the owner the rest of the compose database has. The password is
# read from the container's environment, never printed.
#
# Needs docker, jq and openssl (all checked by make setup).
#
# Environment:
#   PG_CONTAINER  running Postgres container (default: postgres)
#   PG_DB         database name (default: recess)
#   BASELINE      version to assume for a database without history
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DB_DIR="$ROOT/shared/db"
PG_CONTAINER="${PG_CONTAINER:-postgres}"
PG_DB="${PG_DB:-recess}"
MIGRATOR_IMAGE="recess-db-migrate:local"
# The same image docker-compose.yml runs, for the throwaway reference server.
PG_IMAGE="${PG_IMAGE:-$(awk '/^  postgres:/ { f = 1 } f && /image:/ { print $2; exit }' "$ROOT/docker-compose.yml")}"
REF="recess-migrate-ref-$$"
WORK="$(mktemp -d)"

cleanup() {
  docker rm -f "$REF" >/dev/null 2>&1 || true
  rm -rf "$WORK"
}
trap cleanup EXIT

if [ "$(docker inspect -f '{{.State.Running}}' "$PG_CONTAINER" 2>/dev/null || true)" != "true" ]; then
  echo "ERROR: container '$PG_CONTAINER' is not running. Start the stack first (make up)." >&2
  exit 1
fi

psql_live() {
  docker exec "$PG_CONTAINER" psql -v ON_ERROR_STOP=1 -X -q -A -t -U postgres -d "$PG_DB" "$@"
}

# Dump of a schema without what differs between a live compose database and a
# bare one: the migration history, the per-dump key, and the extension made by
# hand for query profiling (docs/database-performance.md).
normalize() {
  grep -v -E '^\\(un)?restrict |pg_stat_statements|^-- Dumped'
}

dump() {
  docker exec "$1" pg_dump -U postgres -d "$PG_DB" --schema-only --no-owner \
    --exclude-table=public.schema_migrations | normalize
}

# baseline_from_schema: print the version whose schema equals the live one.
baseline_from_schema() {
  local pg_image="$PG_IMAGE" live ver file hash match=""
  live=$(dump "$PG_CONTAINER" | openssl dgst -sha256)
  docker run -d --name "$REF" -e POSTGRES_PASSWORD=ref -e POSTGRES_DB="$PG_DB" \
    "$pg_image" >/dev/null
  for _ in $(seq 1 90); do
    docker exec "$REF" pg_isready -q -h 127.0.0.1 -U postgres && break
    sleep 1
  done
  for file in $(find "$DB_DIR/migrations" -name '*.up.sql' | sort); do
    ver=$(basename "$file")
    ver=$((10#${ver%%_*}))
    docker exec -i "$REF" psql -v ON_ERROR_STOP=1 -X -q -U postgres -d "$PG_DB" \
      <"$file" >/dev/null
    hash=$(dump "$REF" | openssl dgst -sha256)
    if [ "$hash" = "$live" ]; then
      match="$ver"
    fi
  done
  printf '%s' "$match"
}

version_line=$(psql_live -c "SELECT to_regclass('public.schema_migrations') IS NOT NULL")
has_schema=$(psql_live -c "SELECT to_regclass('public.rooms') IS NOT NULL")

force_env=()
if [ "$version_line" = "t" ]; then
  echo "==> Migration history found: $(psql_live -c "SELECT 'version ' || version || CASE WHEN dirty THEN ' (dirty)' ELSE '' END FROM schema_migrations")"
elif [ "$has_schema" != "t" ]; then
  echo "==> Empty database: the full chain will be applied"
else
  if [ -n "${BASELINE:-}" ]; then
    baseline="$BASELINE"
    echo "==> Schema without migration history: using BASELINE=$baseline"
  else
    echo "==> Schema without migration history: finding its version (one-time, takes a minute)"
    baseline=$(baseline_from_schema)
    if [ -z "$baseline" ]; then
      echo "ERROR: the live schema matches no migration version (edited by hand?)." >&2
      echo "Pass BASELINE=<version> if you know it, or run make reset." >&2
      exit 1
    fi
    echo "==> The schema is at version $baseline"
  fi
  force_env=(-e "INIT_FORCE_VERSION=$baseline")
fi

echo "==> Building the migrator image"
docker build -q -t "$MIGRATOR_IMAGE" "$DB_DIR" >/dev/null

# Share the Postgres container's network namespace: no need to know the
# compose network, and the database stays unpublished. The password is passed
# by name so it never shows in the process list.
PASSWORD=$(docker exec "$PG_CONTAINER" printenv POSTGRES_PASSWORD)
ENCODED=$(printf '%s' "$PASSWORD" | jq -sRr @uri)
DATABASE_URL="postgres://postgres:${ENCODED}@127.0.0.1:5432/${PG_DB}?sslmode=disable"
export DATABASE_URL

echo "==> Applying pending migrations"
docker run --rm --network "container:$PG_CONTAINER" -e DATABASE_URL \
  ${force_env[@]+"${force_env[@]}"} "$MIGRATOR_IMAGE" \
  | sed -E 's|://[^@]*@|://***@|'

echo "==> schema_migrations: $(psql_live -c "SELECT 'version ' || version || ', dirty=' || dirty FROM schema_migrations")"
