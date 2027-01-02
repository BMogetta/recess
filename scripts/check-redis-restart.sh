#!/usr/bin/env bash
# Starts the compose redis (Valkey) image with infra/redis/start.sh and
# users.acl as a standalone container, restarts it and checks that an ACL user
# can still log in. Guards the restart path: the script reruns in the same
# container, where the rendered ACL file from the first start is still in /tmp.
#
# Needs Docker. Touches no compose project: the container has a unique name
# and publishes no ports. CI runs it in the Validate Compose job.
#
# Usage: bash scripts/check-redis-restart.sh  (from anywhere in the repo)
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
image=$(awk '/^  redis:/ {f=1} f && /image:/ {print $2; exit}' "${ROOT}/docker-compose.yml")
[ -n "$image" ] || { echo "could not read the redis image from docker-compose.yml" >&2; exit 1; }

name="redis-restart-check-$$"
trap 'docker rm -f "$name" >/dev/null 2>&1 || true' EXIT

env_args=(-e REDIS_PASSWORD=check-admin)
while read -r user; do
  var="REDIS_PASSWORD_$(printf '%s' "$user" | tr 'a-z-' 'A-Z_')"
  env_args+=(-e "${var}=check-${user}")
done < <(awk '$1 == "user" && $2 != "admin" {print $2}' "${ROOT}/infra/redis/users.acl")

docker run -d --name "$name" "${env_args[@]}" \
  -v "${ROOT}/infra/redis/users.acl:/usr/local/etc/valkey/users.acl:ro" \
  -v "${ROOT}/infra/redis/start.sh:/usr/local/etc/valkey/start.sh:ro" \
  --entrypoint tini "$image" -- /bin/sh /usr/local/etc/valkey/start.sh >/dev/null

ping() {
  for _ in $(seq 1 30); do
    if docker exec "$name" sh -c 'valkey-cli --user admin --pass "$REDIS_PASSWORD" --no-auth-warning ping' 2>/dev/null | grep -q PONG; then
      return 0
    fi
    sleep 1
  done
  echo "redis did not answer after $1" >&2
  docker logs "$name" 2>&1 | tail -20 >&2
  return 1
}

ping "the first start"
docker restart "$name" >/dev/null
ping "a restart"
docker restart "$name" >/dev/null
ping "a second restart"
echo "redis restarts cleanly"
