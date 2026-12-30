#!/usr/bin/env bash
# wait-for-stack.sh: block until the compose stack started by `make up-test`
# is ready for e2e tests. Every container with a healthcheck must report
# healthy and Traefik must serve the frontend and the auth test-login route.
#
# Usage: bash scripts/wait-for-stack.sh [timeout-seconds]   (default 180)
set -euo pipefail

TIMEOUT="${1:-180}"
BASE="http://localhost"
deadline=$((SECONDS + TIMEOUT))

not_ready() {
  # Containers of the compose project that are not healthy (or not running).
  docker ps -a --filter label=com.docker.compose.project=recess \
    --format '{{.Names}} {{.Status}}' |
    grep -E '\((health: starting|unhealthy)\)|Exited|Restarting|Created' |
    grep -v '^unleash-seeder .*Exited (0)' || true
}

while :; do
  pending="$(not_ready)"
  if [[ -z "$pending" ]] &&
    curl -fs --max-time 5 -o /dev/null "$BASE/" &&
    [[ "$(curl -s --max-time 5 -o /dev/null -w '%{http_code}' "$BASE/auth/test-login")" == "400" ]]; then
    echo "Stack is ready."
    exit 0
  fi
  if ((SECONDS >= deadline)); then
    echo "Stack not ready after ${TIMEOUT}s. Containers not healthy:" >&2
    echo "${pending:-<none, but the HTTP checks through Traefik failed>}" >&2
    exit 1
  fi
  sleep 3
done
