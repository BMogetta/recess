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
# is compared with the live schema (pg_dump --schema-only). Some migrations
# change no schema (data-only statements, a GRANT CONNECT that pg_dump omits),
# so several versions can match. Exactly one match is the baseline. Several
# matches, or none (the live schema was edited by hand), stop with the
# candidates; set BASELINE=<version> to choose.
#
# Guards: it refuses a stack whose ENV is production unless CONFIRM_PRODUCTION=1,
# exits early on a dirty or malformed schema_migrations, and prints the target
# and the versions it will apply before changing anything.
#
# The migrations run as the postgres superuser, like the init scripts, so the
# objects keep the owner the rest of the compose database has. The password is
# read from the container's environment, never printed.
#
# Needs docker, jq and openssl (all checked by make setup).
#
# Environment:
#   PG_CONTAINER         running Postgres container (default: postgres)
#   PG_DB                database name (default: recess)
#   BASELINE             version to assume for a database without history
#   CONFIRM_PRODUCTION   set to 1 to allow a stack whose ENV is production
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DB_DIR="$ROOT/shared/db"
PG_CONTAINER="${PG_CONTAINER:-postgres}"
PG_DB="${PG_DB:-recess}"
MIGRATOR_IMAGE="recess-db-migrate:local"
# The same image docker-compose.yml runs, for the throwaway reference server.
PG_IMAGE="${PG_IMAGE:-$(awk '/^  postgres:/ { f = 1 } f && /image:/ { print $2; exit }' "$ROOT/docker-compose.yml")}"
REF="recess-migrate-ref-$$"

cleanup() {
  docker rm -f "$REF" >/dev/null 2>&1 || true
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

# ENV of the compose stack the target belongs to, read from a sibling service
# container (game-server, else auth-service) of the same compose project. Empty
# when the target is not part of a compose project or no sibling runs.
stack_env() {
  local project svc id
  project=$(docker inspect -f '{{index .Config.Labels "com.docker.compose.project"}}' "$PG_CONTAINER" 2>/dev/null || true)
  [ -n "$project" ] || return 0
  for svc in game-server auth-service; do
    id=$(docker ps -q --filter "label=com.docker.compose.project=$project" \
      --filter "label=com.docker.compose.service=$svc" | head -1)
    if [ -n "$id" ]; then
      docker inspect -f '{{range .Config.Env}}{{println .}}{{end}}' "$id" | sed -n 's/^ENV=//p' | head -1
      return 0
    fi
  done
}

# migration_versions: every version in shared/db/migrations, ascending.
migration_versions() {
  local f
  for f in $(find "$DB_DIR/migrations" -name '*.up.sql' | sort); do
    f=$(basename "$f")
    echo $((10#${f%%_*}))
  done
}

# baseline_from_schema: print every version whose schema equals the live one,
# one per line. Fails (non-zero) when the reference server or a migration
# fails, so that is never mistaken for "no match".
baseline_from_schema() {
  local live ver file hash ready=""
  live=$(dump "$PG_CONTAINER" | openssl dgst -sha256) || return 1
  docker run -d --name "$REF" -e POSTGRES_PASSWORD=ref -e POSTGRES_DB="$PG_DB" \
    "$PG_IMAGE" >/dev/null || return 1
  for _ in $(seq 1 90); do
    if docker exec "$REF" pg_isready -q -h 127.0.0.1 -U postgres; then
      ready=1
      break
    fi
    sleep 1
  done
  if [ -z "$ready" ]; then
    echo "ERROR: the throwaway Postgres was not ready after 90s" >&2
    return 1
  fi
  for file in $(find "$DB_DIR/migrations" -name '*.up.sql' | sort); do
    ver=$(basename "$file")
    ver=$((10#${ver%%_*}))
    docker exec -i "$REF" psql -v ON_ERROR_STOP=1 -X -q -U postgres -d "$PG_DB" \
      <"$file" >/dev/null || {
      echo "ERROR: reference migration $file failed" >&2
      return 1
    }
    hash=$(dump "$REF" | openssl dgst -sha256) || return 1
    if [ "$hash" = "$live" ]; then
      echo "$ver"
    fi
  done
}

env_name=$(stack_env)
if [ "$env_name" = "production" ] && [ "${CONFIRM_PRODUCTION:-}" != "1" ]; then
  echo "ERROR: '$PG_CONTAINER' belongs to a stack running with ENV=production." >&2
  echo "Migrating it by hand is a deliberate step: take a backup, then set CONFIRM_PRODUCTION=1." >&2
  exit 1
fi

has_history=$(psql_live -c "SELECT to_regclass('public.schema_migrations') IS NOT NULL")
has_schema=$(psql_live -c "SELECT to_regclass('public.rooms') IS NOT NULL")

force_env=()
current=0
if [ "$has_history" = "t" ]; then
  rows=$(psql_live -c "SELECT count(*) FROM schema_migrations")
  if [ "$rows" != "1" ]; then
    echo "ERROR: schema_migrations has $rows rows (expected 1), so the version is unknown." >&2
    echo "Drop it (DROP TABLE schema_migrations) and run BASELINE=<version> make migrate," >&2
    echo "or drop it and let make migrate find the version, or run make reset." >&2
    exit 1
  fi
  current=$(psql_live -c "SELECT version FROM schema_migrations")
  if [ "$(psql_live -c "SELECT dirty FROM schema_migrations")" = "t" ]; then
    echo "ERROR: schema_migrations is dirty at version $current: a migration failed half way." >&2
    echo "Repair the database by hand, then drop the table (DROP TABLE schema_migrations) and run" >&2
    echo "BASELINE=<version> make migrate with the last version that fully applied, or run make reset." >&2
    exit 1
  fi
elif [ "$has_schema" != "t" ]; then
  echo "==> Empty database: the full chain will be applied"
else
  if [ -n "${BASELINE:-}" ]; then
    current="$BASELINE"
    echo "==> Schema without migration history: using BASELINE=$current"
  else
    echo "==> Schema without migration history: finding its version (one-time, takes a minute)"
    candidates=$(baseline_from_schema) || exit 1
    count=$(printf '%s' "$candidates" | grep -c . || true)
    if [ "$count" = "0" ]; then
      echo "ERROR: the live schema matches no migration version (edited by hand?)." >&2
      echo "Pass BASELINE=<version> if you know it, or run make reset." >&2
      exit 1
    elif [ "$count" != "1" ]; then
      echo "ERROR: the live schema matches several versions (migrations that change no schema):" >&2
      echo "$candidates" | sed 's/^/  /' >&2
      echo "Pick the one the database is at and run: BASELINE=<version> make migrate." >&2
      exit 1
    fi
    current="$candidates"
    echo "==> The schema is at version $current"
  fi
  force_env=(-e "INIT_FORCE_VERSION=$current")
fi

pending=$(migration_versions | awk -v c="$current" '$1 > c' | paste -sd' ' -)
echo "==> Target: container $PG_CONTAINER, database $PG_DB${env_name:+, stack ENV=$env_name}"
echo "==> Current version: $current"
echo "==> Will apply: ${pending:-nothing}"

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
