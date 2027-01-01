#!/usr/bin/env bash
# check-compose-ports.sh: fail when a compose service publishes a host port
# without an explicit loopback address (127.0.0.1 or ::1). A bare
# "8080:80" listens on every host interface, so anything on the LAN could
# reach the service around the reverse proxy and the Cloudflare tunnel.
#
# It reads the resolved configuration (docker compose config), so a port built
# from a variable such as TRAEFIK_HTTPS_BIND is checked with the value it
# gets by default, and every profile is enabled. Publishing elsewhere on
# purpose is a deployment choice made with that variable, not in the file.
#
# Needs docker compose (config does not start anything) and jq.
# Usage: make check-compose-ports   (also run by make lint and the CI
# "Validate Compose" job)
set -euo pipefail

cd "$(dirname "$0")/.."

# The file sets the repo supports, as the Makefile and CI combine them.
SETS=(
  "-f docker-compose.yml -f docker-compose.services.yml -f docker-compose.monitoring.yml"
  "-f docker-compose.yml -f docker-compose.override.yml"
  "-f docker-compose.yml -f docker-compose.override.yml -f docker-compose.openbao.yml"
  "-f docker-compose.yml -f docker-compose.smoke.yml"
)

# Interpolation needs no real values here: config only resolves the file.
export CLOUDFLARE_TUNNEL_TOKEN="${CLOUDFLARE_TUNNEL_TOKEN:-stub-for-validation}"
export TEST_MODE="${TEST_MODE:-true}"
# The defaults are what is checked, not a bind the caller's shell overrides.
unset TRAEFIK_HTTP_BIND TRAEFIK_HTTPS_BIND

# Published ports whose host_ip is not loopback (absent counts as all
# interfaces). Ports with no published value are container-only and fine.
FILTER='
  .services | to_entries[] | .key as $svc
  | (.value.ports // [])[]
  | select(.published != null and .published != "")
  | select((.host_ip // "") as $ip | ($ip == "127.0.0.1" or $ip == "::1") | not)
  | "\($svc): \(.host_ip // "all interfaces"):\(.published) -> \(.target)"
'

fail=0
for set in "${SETS[@]}"; do
  # shellcheck disable=SC2086 # the set is a list of flags
  out=$(docker compose --env-file /dev/null $set --profile '*' config --format json 2>/dev/null | jq -r "$FILTER") || {
    echo "ERROR: docker compose config failed for: $set" >&2
    exit 1
  }
  if [ -n "$out" ]; then
    echo "Ports published without a loopback address ($set):" >&2
    echo "$out" | sed 's/^/  /' >&2
    fail=1
  fi
done

if [ "$fail" = 1 ]; then
  echo "Bind them to 127.0.0.1 (for example \"127.0.0.1:8080:80\") or through a variable that defaults to it." >&2
  exit 1
fi
echo "OK: every published compose port is bound to loopback"
