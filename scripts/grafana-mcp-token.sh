#!/usr/bin/env bash
# Give Claude Code's Grafana MCP server (.mcp.json) a token for the local
# Grafana. Idempotent: creates the Viewer service account "claude-mcp" when
# missing, mints a token and writes it into the gitignored env file as
# GRAFANA_MCP_TOKEN (replacing an existing line). Keeps the current token when
# it still works; FORCE=1 mints a new one. The token and the admin password
# are never printed and never appear in a process argument list.
#
# Admin credentials: GRAFANA_ADMIN_PASSWORD from the env file, else Grafana's
# dev default (admin), as in docker-compose.monitoring.yml. Needs curl and jq.
#
# Usage: scripts/grafana-mcp-token.sh [env-file]
# Env:   GRAFANA_URL (default http://localhost:53000), FORCE=1
set -euo pipefail

env_file=${1:-.env}
url=${GRAFANA_URL:-http://localhost:53000}
sa_name=claude-mcp

for tool in curl jq; do
  command -v "$tool" >/dev/null 2>&1 || { echo "error: $tool is required" >&2; exit 1; }
done

# Read one variable from the env file without sourcing it.
env_value() {
  [ -f "$env_file" ] || return 0
  { grep -E "^(export[[:space:]]+)?$1=" "$env_file" || true; } | tail -n 1 | sed -E "s/^(export[[:space:]]+)?$1=//; s/^[\"']//; s/[\"']\$//"
}

# curl with credentials read from stdin (-K -), so they stay out of argv.
# $1 = "basic" or "bearer", $2 = secret, rest = curl args.
api() {
  local mode=$1 secret=$2
  shift 2
  if [ "$mode" = basic ]; then
    printf 'user = "admin:%s"\n' "$secret" | curl -sS -K - "$@"
  else
    printf 'header = "Authorization: Bearer %s"\n' "$secret" | curl -sS -K - "$@"
  fi
}

if ! curl -sS -o /dev/null --max-time 5 "$url/api/health"; then
  echo "error: Grafana not reachable at $url (start it with make up-all)" >&2
  exit 1
fi

current=$(env_value GRAFANA_MCP_TOKEN)
if [ "${FORCE:-}" != "1" ] && [ -n "$current" ]; then
  code=$(api bearer "$current" -o /dev/null -w '%{http_code}' "$url/api/user" || true)
  if [ "$code" = 200 ]; then
    echo "GRAFANA_MCP_TOKEN in $env_file still works; keeping it (FORCE=1 to mint a new one)"
    exit 0
  fi
fi

admin_pw=$(env_value GRAFANA_ADMIN_PASSWORD)
admin_pw=${admin_pw:-admin}

search=$(api basic "$admin_pw" -f --get --data-urlencode "query=$sa_name" "$url/api/serviceaccounts/search") || {
  echo "error: Grafana rejected the admin credentials (check GRAFANA_ADMIN_PASSWORD in $env_file)" >&2
  exit 1
}
sa_id=$(printf '%s' "$search" | jq -r --arg n "$sa_name" '[.serviceAccounts[] | select(.name == $n)][0].id // empty')

if [ -z "$sa_id" ]; then
  sa_id=$(api basic "$admin_pw" -f -H 'Content-Type: application/json' \
    -d "{\"name\":\"$sa_name\",\"role\":\"Viewer\"}" "$url/api/serviceaccounts" | jq -r '.id')
  echo "created Viewer service account $sa_name"
fi

# Drop earlier tokens so repeated runs do not pile them up.
for token_id in $(api basic "$admin_pw" -f "$url/api/serviceaccounts/$sa_id/tokens" | jq -r '.[].id'); do
  api basic "$admin_pw" -f -X DELETE -o /dev/null "$url/api/serviceaccounts/$sa_id/tokens/$token_id"
done

token=$(api basic "$admin_pw" -f -H 'Content-Type: application/json' \
  -d "{\"name\":\"$sa_name-$(date +%Y%m%d%H%M%S)\"}" "$url/api/serviceaccounts/$sa_id/tokens" | jq -r '.key')
if [ -z "$token" ] || [ "$token" = null ]; then
  echo "error: Grafana returned no token" >&2
  exit 1
fi

touch "$env_file"
chmod 600 "$env_file"
tmp=$(mktemp "${env_file}.XXXXXX")
trap 'rm -f "$tmp"' EXIT
chmod 600 "$tmp"
grep -Ev "^(export[[:space:]]+)?GRAFANA_MCP_TOKEN=" "$env_file" >"$tmp" || true
echo "GRAFANA_MCP_TOKEN=$token" >>"$tmp"
# Write through the existing file so a symlinked env file stays a symlink.
cat "$tmp" >"$env_file"

echo "wrote GRAFANA_MCP_TOKEN to $env_file; restart Claude Code with make claude"
