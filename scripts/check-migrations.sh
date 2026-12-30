#!/usr/bin/env bash
# check-migrations.sh: apply the full shared/db migration chain on fresh
# Postgres instances, the way each environment does it, and compare results.
#
#   1. Production path: build the recess-db-migrate image (golang-migrate +
#      entrypoint.sh) and run it twice as a non-superuser database owner,
#      with the prod seed. The second run must be a no-op, and
#      schema_migrations must end at the newest *.up.sql version, not dirty.
#   2. docker-compose path: boot Postgres with shared/db/migrations mounted
#      as /docker-entrypoint-initdb.d (000 init, *.up.sql, 998 grants,
#      999 dev seed with TEST_MODE=true). Init failures exit the container.
#   3. Both paths must produce the same schema (pg_dump --schema-only,
#      owners and privileges ignored).
#
# Requires only Docker. Usage: make check-migrations
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DB_DIR="$ROOT/shared/db"
# Default to the postgres image docker-compose.yml runs.
PG_IMAGE="${PG_IMAGE:-$(awk '/^  postgres:/ { f = 1 } f && /image:/ { print $2; exit }' "$ROOT/docker-compose.yml")}"
if [ -z "$PG_IMAGE" ]; then
  echo "ERROR: could not read the postgres image from docker-compose.yml; set PG_IMAGE" >&2
  exit 1
fi
MIGRATOR_IMAGE="recess-db-migrate:check"
PREFIX="recess-migcheck-$$"
NET="$PREFIX"
PROD="$PREFIX-prod"
COMPOSE="$PREFIX-compose"
WORK="$(mktemp -d)"

cleanup() {
  docker rm -f "$PROD" "$COMPOSE" >/dev/null 2>&1 || true
  docker network rm "$NET" >/dev/null 2>&1 || true
  rm -rf "$WORK"
}
trap cleanup EXIT

# wait_ready <container>: wait until Postgres accepts TCP connections. The
# image's init phase listens on the unix socket only, so TCP readiness means
# every init script has finished. A container that exits failed init.
wait_ready() {
  local c="$1"
  for _ in $(seq 1 90); do
    if [ "$(docker inspect -f '{{.State.Running}}' "$c")" != "true" ]; then
      echo "ERROR: $c exited during startup:" >&2
      docker logs "$c" >&2 || true
      return 1
    fi
    if docker exec "$c" pg_isready -q -h 127.0.0.1 -U postgres; then
      return 0
    fi
    sleep 1
  done
  echo "ERROR: $c not ready after 90s:" >&2
  docker logs "$c" >&2 || true
  return 1
}

psql_super() {
  local c="$1"; shift
  docker exec "$c" psql -v ON_ERROR_STOP=1 -X -q -U postgres -d recess "$@"
}

dump_schema() {
  # \restrict / \unrestrict lines carry a random per-dump key.
  docker exec "$1" pg_dump -U postgres -d recess --schema-only --no-owner \
    --no-privileges --exclude-table=public.schema_migrations \
    | grep -v -E '^\\(un)?restrict '
}

latest=$(find "$DB_DIR/migrations" -name '*.up.sql' -exec basename {} \; | sort | tail -1)
expected_version=$((10#${latest%%_*}))

echo "==> Building migrator image from shared/db"
# Same OCI labels as the CI-built image (version = its sha-<short> tag).
revision="$(git -C "$ROOT" rev-parse HEAD 2>/dev/null || echo unknown)"
label_args=()
while IFS= read -r label; do
  label_args+=(--label "$label")
done < <("$ROOT/scripts/oci-labels.sh" db-migrate "sha-${revision:0:7}" "$revision")
docker build -q "${label_args[@]}" -t "$MIGRATOR_IMAGE" "$DB_DIR" >/dev/null

docker network create "$NET" >/dev/null

echo "==> Production path: golang-migrate as database owner"
docker run -d --name "$PROD" --network "$NET" \
  -e POSTGRES_PASSWORD=check -e POSTGRES_DB=recess "$PG_IMAGE" >/dev/null
wait_ready "$PROD"
# Mirror the cluster: the app role owns the database but is not a superuser.
psql_super "$PROD" -c "CREATE ROLE app LOGIN PASSWORD 'check'" \
  -c "ALTER DATABASE recess OWNER TO app"
url="postgres://app:check@$PROD:5432/recess?sslmode=disable"
for run in 1 2; do
  echo "--- migrator run $run"
  docker run --rm --network "$NET" -e DATABASE_URL="$url" -e APPLY_SEED=prod \
    "$MIGRATOR_IMAGE"
done
state=$(psql_super "$PROD" -A -t -c "SELECT version || ':' || dirty FROM schema_migrations")
if [ "$state" != "$expected_version:false" ]; then
  echo "ERROR: schema_migrations is '$state', expected '$expected_version:false' ($latest)" >&2
  exit 1
fi
echo "schema_migrations at version $expected_version, clean"

echo "==> docker-compose path: initdb scripts"
docker run -d --name "$COMPOSE" --network "$NET" \
  -e POSTGRES_USER=postgres -e POSTGRES_PASSWORD=check -e POSTGRES_DB=recess \
  -e RECESS_DB_PASSWORD=check -e UNLEASH_DB_PASSWORD=check -e TEST_MODE=true \
  -v "$DB_DIR/migrations:/docker-entrypoint-initdb.d:ro" \
  -v "$DB_DIR/seeds:/seeds:ro" \
  "$PG_IMAGE" >/dev/null
wait_ready "$COMPOSE"
echo "initdb scripts applied"

echo "==> Comparing schemas"
dump_schema "$PROD" >"$WORK/prod.sql"
dump_schema "$COMPOSE" >"$WORK/compose.sql"
if ! grep -q 'CREATE TABLE' "$WORK/prod.sql"; then
  echo "ERROR: schema dump is empty; the comparison would prove nothing" >&2
  exit 1
fi
if ! diff -u "$WORK/prod.sql" "$WORK/compose.sql"; then
  echo "ERROR: production and docker-compose paths produce different schemas" >&2
  exit 1
fi
echo "OK: migration chain applies on both paths and schemas match"
