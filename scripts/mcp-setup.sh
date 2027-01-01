#!/usr/bin/env bash
# Prepare Claude Code's project MCP servers (.mcp.json) against a running
# local stack: the Grafana token, the Postgres and Redis MCP passwords in the
# env file, the recess-game dependencies, then a connectivity check of every
# backend. Reports ok or what is missing per backend; never prints a secret
# and keeps credentials out of process argument lists.
#
# Usage: scripts/mcp-setup.sh [env-file]
# Env:   GRAFANA_URL (default http://localhost:53000), APP_URL (default
#        http://localhost), POSTGRES_CONTAINER (postgres), REDIS_CONTAINER
#        (redis)
set -euo pipefail

env_file=${1:-.env}
script_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
repo_root=$(cd "$script_dir/.." && pwd)
grafana_url=${GRAFANA_URL:-http://localhost:53000}
app_url=${APP_URL:-http://localhost}
pg_container=${POSTGRES_CONTAINER:-postgres}
redis_container=${REDIS_CONTAINER:-redis}

# Dev defaults, the same as docker-compose.yml and .mcp.json fall back to.
default_pg_password=claude_ro
default_redis_password=recess-claude-mcp

missing=0

# Read one variable from the env file without sourcing it.
env_value() {
  [ -f "$env_file" ] || return 0
  { grep -E "^(export[[:space:]]+)?$1=" "$env_file" || true; } | tail -n 1 | sed -E "s/^(export[[:space:]]+)?$1=//; s/^[\"']//; s/[\"']\$//"
}

# Append KEY=value to the env file unless the key is already there. Never
# changes an existing line.
ensure_key() {
  local key=$1 value=$2
  if [ -f "$env_file" ] && grep -Eq "^(export[[:space:]]+)?$key=" "$env_file"; then
    echo "ok       $key already in $env_file"
    return 0
  fi
  touch "$env_file"
  chmod 600 "$env_file"
  # Start on a fresh line when the file does not end with one.
  if [ -s "$env_file" ] && [ -n "$(tail -c 1 "$env_file")" ]; then
    printf '\n' >>"$env_file"
  fi
  printf '%s=%s\n' "$key" "$value" >>"$env_file"
  echo "added    $key to $env_file (dev default)"
}

report() { # status name detail
  if [ "$1" = ok ]; then
    printf 'ok       %-9s %s\n' "$2" "$3"
  else
    printf 'missing  %-9s %s\n' "$2" "$3"
    missing=1
  fi
}

has_container() {
  local names
  names=$(docker ps --format '{{.Names}}' 2>/dev/null || true)
  grep -qx "$1" <<<"$names"
}

port_open() { # host port
  (exec 3<>"/dev/tcp/$1/$2") 2>/dev/null
}

echo "== Grafana token"
if bash "$script_dir/grafana-mcp-token.sh" "$env_file"; then
  grafana_token_ok=1
else
  grafana_token_ok=0
  missing=1
fi

echo "== Passwords in $env_file"
ensure_key CLAUDE_MCP_RO_PASSWORD "$default_pg_password"
ensure_key REDIS_PASSWORD_CLAUDE_MCP "$default_redis_password"

echo "== recess-game dependencies"
if [ -d "$repo_root/tools/mcp-game/node_modules" ]; then
  echo "ok       tools/mcp-game/node_modules present"
elif (cd "$repo_root/tools/mcp-game" && npm install --no-audit --no-fund --silent); then
  echo "ok       npm install in tools/mcp-game"
else
  echo "missing  npm install in tools/mcp-game failed"
  missing=1
fi

echo "== Backends"

# Grafana API with the service account token (bearer read from stdin, not argv).
token=$(env_value GRAFANA_MCP_TOKEN)
if [ "$grafana_token_ok" = 1 ] && [ -n "$token" ]; then
  code=$(printf 'header = "Authorization: Bearer %s"\n' "$token" |
    curl -sS -K - -o /dev/null -w '%{http_code}' --max-time 5 "$grafana_url/api/user" 2>/dev/null || true)
  if [ "$code" = 200 ]; then
    report ok grafana "API answers with GRAFANA_MCP_TOKEN at $grafana_url"
  else
    report missing grafana "API answered ${code:-no response} with GRAFANA_MCP_TOKEN (run FORCE=1 make grafana-mcp-token)"
  fi
else
  report missing grafana "no working GRAFANA_MCP_TOKEN (is make up-all running?)"
fi

# Postgres: login as the read-only role on the published loopback port.
pg_password=$(env_value CLAUDE_MCP_RO_PASSWORD)
pg_password=${pg_password:-$default_pg_password}
if command -v psql >/dev/null 2>&1; then
  if PGPASSWORD=$pg_password PGCONNECT_TIMEOUT=5 psql -h 127.0.0.1 -p 55432 -U claude_mcp_ro -d recess -tAc 'select 1' >/dev/null 2>&1; then
    report ok postgres "claude_mcp_ro logs in on 127.0.0.1:55432"
  else
    report missing postgres "claude_mcp_ro login failed on 127.0.0.1:55432 (stack up? CLAUDE_MCP_RO_PASSWORD matches the database role?)"
  fi
elif has_container "$pg_container"; then
  if ! port_open 127.0.0.1 55432; then
    report missing postgres "nothing listens on 127.0.0.1:55432"
  elif PGPASSWORD=$pg_password docker exec -e PGPASSWORD "$pg_container" \
    psql -h 127.0.0.1 -U claude_mcp_ro -d recess -tAc 'select 1' >/dev/null 2>&1; then
    report ok postgres "claude_mcp_ro logs in (checked inside the $pg_container container; port 55432 is open)"
  else
    report missing postgres "claude_mcp_ro login failed (CLAUDE_MCP_RO_PASSWORD matches the database role?)"
  fi
else
  report missing postgres "no psql and no $pg_container container"
fi

# Redis: AUTH as the claude-mcp ACL user on the published loopback port.
redis_password=$(env_value REDIS_PASSWORD_CLAUDE_MCP)
redis_password=${redis_password:-$default_redis_password}
redis_reply=""
if command -v redis-cli >/dev/null 2>&1; then
  redis_reply=$(REDISCLI_AUTH=$redis_password redis-cli -h 127.0.0.1 -p 56379 --user claude-mcp --no-auth-warning ping 2>/dev/null || true)
  where="127.0.0.1:56379"
elif has_container "$redis_container"; then
  if port_open 127.0.0.1 56379; then
    redis_reply=$(REDISCLI_AUTH=$redis_password docker exec -e REDISCLI_AUTH "$redis_container" \
      redis-cli --user claude-mcp --no-auth-warning ping 2>/dev/null || true)
  fi
  where="inside the $redis_container container, host port 56379"
else
  where="no redis-cli and no $redis_container container"
fi
if [ "$redis_reply" = PONG ]; then
  report ok redis "claude-mcp authenticates ($where)"
else
  report missing redis "claude-mcp AUTH failed ($where; REDIS_PASSWORD_CLAUDE_MCP matches infra/redis/users.acl?)"
fi

# App URL through Traefik.
code=$(curl -sS -o /dev/null -w '%{http_code}' --max-time 5 "$app_url" 2>/dev/null || true)
case "$code" in
  2* | 3*) report ok app "$app_url answers $code" ;;
  *) report missing app "$app_url answered ${code:-no response} (make up-app or make up-all starts Traefik and the frontend)" ;;
esac

echo
if [ "$missing" = 0 ]; then
  echo "All backends are reachable. Start Claude Code with: make claude"
else
  echo "Some backends are missing (see above). Fix them, re-run make mcp-setup, then start Claude Code with: make claude"
  exit 1
fi
