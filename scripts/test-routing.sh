#!/usr/bin/env bash
# test-routing.sh — verify Traefik routes requests to the correct service.
#
# Logic: a response other than 404/502/503 means Traefik routed to the right
# service. We check specific status codes where predictable.
#
# Requires: make up-app (or make up-test) running. CI runs it from the E2E
# workflow against the test stack, in development and production routing.
# Usage: make test-routing
set -euo pipefail

BASE="http://localhost"
PASS=0
FAIL=0
SKIP=0
FAKE_UUID="00000000-0000-0000-0000-000000000001"

GREEN='\033[0;32m'
RED='\033[0;31m'
NC='\033[0m'

# check "description" expected_status METHOD /path
check() {
  local description="$1"
  local expected_status="$2"
  local method="$3"
  local path="$4"

  actual=$(curl -s -o /dev/null -w "%{http_code}" -X "$method" "$BASE$path" \
    -H "Content-Type: application/json" 2>/dev/null)

  if [ "$actual" = "$expected_status" ]; then
    echo -e "  ${GREEN}✓${NC} $description ($actual)"
    PASS=$((PASS + 1))
  else
    echo -e "  ${RED}✗${NC} $description (expected $expected_status, got $actual)"
    FAIL=$((FAIL + 1))
  fi
}

# check_not "description" rejected_status METHOD /path
check_not() {
  local description="$1"
  local rejected="$2"
  local method="$3"
  local path="$4"

  actual=$(curl -s -o /dev/null -w "%{http_code}" -X "$method" "$BASE$path" \
    -H "Content-Type: application/json" 2>/dev/null)

  if [ "$actual" != "$rejected" ]; then
    echo -e "  ${GREEN}✓${NC} $description ($actual, not $rejected)"
    PASS=$((PASS + 1))
  else
    echo -e "  ${RED}✗${NC} $description (got $rejected — route not matched)"
    FAIL=$((FAIL + 1))
  fi
}

echo "Waiting for services to be healthy..."
for svc in game-server auth-service user-service chat-service ws-gateway rating-service notification-service match-service; do
  for i in $(seq 1 30); do
    if docker inspect --format='{{.State.Health.Status}}' "$svc" 2>/dev/null | grep -q healthy; then
      break
    fi
    if [ "$i" = "30" ]; then
      echo "Timeout waiting for $svc"
      exit 1
    fi
    sleep 1
  done
done
echo ""

# -- game-server (priority 10 catchall) ---------------------------------------
echo "game-server (catchall /api):"
check     "GET /api/v1/games"             401 GET  "/api/v1/games"
check     "GET /api/v1/bots/profiles"     401 GET  "/api/v1/bots/profiles"
check     "GET /api/v1/sessions/{id}"     401 GET  "/api/v1/sessions/$FAKE_UUID"
# Must not match user-service's .../friends rule.
check     "GET /api/v1/players/{id}/friend-games" 401 GET "/api/v1/players/$FAKE_UUID/friend-games"
check     "GET /api/v1/admin/stats"      401 GET  "/api/v1/admin/stats"
echo ""

# -- auth-service (priority 100) ----------------------------------------------
echo "auth-service (/auth/*):"
check_not "GET /auth/github (redirect)"   404 GET  "/auth/github"
check     "GET /auth/me (no cookie)"      401 GET  "/auth/me"
echo ""

# -- user-service (priority 50) -----------------------------------------------
echo "user-service (profiles, friends, settings, admin):"
check     "GET /api/v1/players/{id}/profile"        401 GET  "/api/v1/players/$FAKE_UUID/profile"
check     "PUT /api/v1/players/{id}/profile/avatar" 401 PUT  "/api/v1/players/$FAKE_UUID/profile/avatar"
check     "GET /api/v1/players/{id}/friends"        401 GET  "/api/v1/players/$FAKE_UUID/friends"
check     "GET /api/v1/players/{id}/settings"       401 GET  "/api/v1/players/$FAKE_UUID/settings"
check     "GET /api/v1/players/search"              401 GET  "/api/v1/players/search?q=test"
check     "POST /api/v1/players/{id}/block/{tid}"    401 POST "/api/v1/players/$FAKE_UUID/block/$FAKE_UUID"
check     "GET /api/v1/players/{id}/blocks"         401 GET  "/api/v1/players/$FAKE_UUID/blocks"
check     "GET /api/v1/players/{id}/achievements"   401 GET  "/api/v1/players/$FAKE_UUID/achievements"
check     "GET /api/v1/achievements/definitions"    200 GET  "/api/v1/achievements/definitions"
check     "POST /api/v1/players/{id}/report"        401 POST "/api/v1/players/$FAKE_UUID/report"
check     "POST /api/v1/players/{id}/feedback"      401 POST "/api/v1/players/$FAKE_UUID/feedback"
check     "GET /api/v1/admin/players"               401 GET  "/api/v1/admin/players"
check     "GET /api/v1/admin/allowed-emails"        401 GET  "/api/v1/admin/allowed-emails"
check     "GET /api/v1/admin/players/{id}/bans"      401 GET  "/api/v1/admin/players/$FAKE_UUID/bans"
check     "GET /api/v1/admin/reports"               401 GET  "/api/v1/admin/reports"
check     "GET /api/v1/admin/feedback"              401 GET  "/api/v1/admin/feedback"
check     "GET /api/v1/admin/audit-logs"            401 GET  "/api/v1/admin/audit-logs"
check     "POST /api/v1/admin/broadcast"            401 POST "/api/v1/admin/broadcast"
check     "GET /api/v1/admin/dead-letters"          401 GET  "/api/v1/admin/dead-letters"
check     "POST /api/v1/admin/dead-letters/replay"  401 POST "/api/v1/admin/dead-letters/replay"
check     "POST /api/v1/admin/dead-letters/discard" 401 POST "/api/v1/admin/dead-letters/discard"
echo ""

# -- chat-service (priority 50) -----------------------------------------------
echo "chat-service (messages, DMs):"
check_not "GET /api/v1/players/{id}/dm"        404 GET  "/api/v1/players/$FAKE_UUID/dm"
check_not "GET /api/v1/rooms/{id}/messages"    404 GET  "/api/v1/rooms/$FAKE_UUID/messages"
check_not "GET /api/v1/players/{id}/dm/conversations" 404 GET "/api/v1/players/$FAKE_UUID/dm/conversations"
check_not "GET /api/v1/dm/gifs (GIF search)"    404 GET  "/api/v1/dm/gifs?q=cat"
check_not "GET /api/v1/dm/gifs/config"         404 GET  "/api/v1/dm/gifs/config"
echo ""

# -- rating-service (priority 50) ---------------------------------------------
echo "rating-service (ratings, leaderboard):"
check     "GET /api/v1/ratings/tictactoe/leaderboard"  401 GET  "/api/v1/ratings/tictactoe/leaderboard"
check     "GET /api/v1/players/{id}/ratings/tictactoe" 401 GET  "/api/v1/players/$FAKE_UUID/ratings/tictactoe"
echo ""

# -- notification-service (priority 50) ---------------------------------------
echo "notification-service:"
check     "GET /api/v1/players/{id}/notifications"  401 GET  "/api/v1/players/$FAKE_UUID/notifications"
check     "POST /api/v1/notifications/{id}/read"    401 POST "/api/v1/notifications/$FAKE_UUID/read"
echo ""

# -- match-service (priority 50) ----------------------------------------------
echo "match-service (queue):"
check     "POST /api/v1/queue"            401 POST "/api/v1/queue"
check     "GET /api/v1/queue/status"      401 GET "/api/v1/queue/status"
check     "DELETE /api/v1/queue/players/{id}/state" 401 DELETE "/api/v1/queue/players/$FAKE_UUID/state"
echo ""

# -- ws-gateway (priority 150) ------------------------------------------------
echo "ws-gateway (/ws/*):"
check_not "GET /ws/rooms/{id}"            404 GET  "/ws/rooms/$FAKE_UUID"
check_not "GET /ws/players/{id}"          404 GET  "/ws/players/$FAKE_UUID"
echo ""

# -- ws-gateway-presence (priority 50) ----------------------------------------
echo "ws-gateway (/api/v1/presence):"
check     "GET /api/v1/presence"           401 GET  "/api/v1/presence"
echo ""

# -- grafana (subdomain) -------------------------------------------------------
echo "grafana (grafana.localhost):"
actual=$(curl -s -o /dev/null -w "%{http_code}" -H "Host: grafana.localhost" http://localhost/ 2>/dev/null)
if [ "$actual" != "404" ] && [ "$actual" != "502" ] && [ "$actual" != "503" ]; then
  echo -e "  ${GREEN}✓${NC} GET grafana.localhost ($actual)"
  PASS=$((PASS + 1))
else
  echo -e "  ${RED}✗${NC} GET grafana.localhost (got $actual — not routed)"
  FAIL=$((FAIL + 1))
fi
echo ""

# -- unleash (subdomain) --------------------------------------------------------
# The file provider routes UNLEASH_HOST, plus unleash.localhost unless
# ENV=production (infra/traefik/config/unleash.yml). Both values are read from
# the running traefik container, not the caller's shell. Outside production the
# local name must reach Unleash; in production it must not, and only
# UNLEASH_HOST does. The E2E workflow runs this script twice, the second time
# with traefik and unleash recreated as ENV=production with a custom
# UNLEASH_HOST.
#
# An unrouted host falls to the frontend catchall, which answers any path with
# the SPA page (200), so the status code cannot tell. Unleash's /health body
# ({"health":"GOOD"}) does.
echo "unleash (unleash.localhost):"
container_env() {
  docker inspect -f '{{range .Config.Env}}{{println .}}{{end}}' "$1" 2>/dev/null | sed -n "s/^$2=//p" | head -1
}
reaches_unleash() {
  curl -s --max-time 5 -H "Host: $1" http://localhost/health 2>/dev/null | grep -q '"health"'
}
stack_env=$(container_env traefik ENV)
unleash_host=$(container_env traefik UNLEASH_HOST)
unleash_host="${unleash_host:-unleash.localhost}"
if [ "${stack_env:-development}" = "production" ]; then
  if reaches_unleash unleash.localhost; then
    echo -e "  ${RED}✗${NC} GET unleash.localhost reaches Unleash in production"
    FAIL=$((FAIL + 1))
  else
    echo -e "  ${GREEN}✓${NC} GET unleash.localhost does not reach Unleash in production"
    PASS=$((PASS + 1))
  fi
elif reaches_unleash unleash.localhost; then
  echo -e "  ${GREEN}✓${NC} GET unleash.localhost reaches Unleash"
  PASS=$((PASS + 1))
else
  echo -e "  ${RED}✗${NC} GET unleash.localhost does not reach Unleash"
  FAIL=$((FAIL + 1))
fi
if [ "$unleash_host" != "unleash.localhost" ]; then
  if reaches_unleash "$unleash_host"; then
    echo -e "  ${GREEN}✓${NC} GET UNLEASH_HOST $unleash_host reaches Unleash"
    PASS=$((PASS + 1))
  else
    echo -e "  ${RED}✗${NC} GET UNLEASH_HOST $unleash_host does not reach Unleash"
    FAIL=$((FAIL + 1))
  fi
fi
echo ""

# -- internal endpoints must not be reachable through the public entrypoint ---
# Traefik's own metrics live on the internal `metrics` entrypoint. Any 200 on
# :80 must be the frontend's SPA fallback, never a Prometheus exposition.
echo "internal endpoints (not public):"
# /auth/bot-login is left out of the auth-service route (bot-runner calls
# auth-service directly). Reaching auth-service through Traefik would show
# as its 401 (no secret) or as its proxy refusal (X-Internal-Only header).
bot_headers=$(curl -s -o /dev/null -D - -w "%{http_code}" -X POST "$BASE/auth/bot-login" 2>/dev/null || true)
bot_status=$(printf '%s' "$bot_headers" | tail -n 1)
if [ "$bot_status" = "401" ] || printf '%s' "$bot_headers" | grep -qi '^x-internal-only:'; then
  echo -e "  ${RED}✗${NC} POST /auth/bot-login reaches auth-service on the public entrypoint ($bot_status)"
  FAIL=$((FAIL + 1))
else
  echo -e "  ${GREEN}✓${NC} POST /auth/bot-login not routed to auth-service ($bot_status)"
  PASS=$((PASS + 1))
fi
# auth-service's JWK Set sits outside the /auth prefix, so no route reaches
# it. Reaching it would show as a key set or as its proxy refusal.
jwks_out=$(curl -s -D - "$BASE/.well-known/jwks.json" 2>/dev/null || true)
if printf '%s' "$jwks_out" | grep -qi '^x-internal-only:' || printf '%s' "$jwks_out" | grep -q '"kty":"OKP"'; then
  echo -e "  ${RED}✗${NC} GET /.well-known/jwks.json reaches auth-service on the public entrypoint"
  FAIL=$((FAIL + 1))
else
  echo -e "  ${GREEN}✓${NC} GET /.well-known/jwks.json not routed to auth-service"
  PASS=$((PASS + 1))
fi
if curl -s "$BASE/metrics" 2>/dev/null | grep -q '^# HELP traefik_'; then
  echo -e "  ${RED}✗${NC} GET /metrics serves Traefik metrics on the public entrypoint"
  FAIL=$((FAIL + 1))
else
  echo -e "  ${GREEN}✓${NC} GET /metrics does not expose Traefik metrics"
  PASS=$((PASS + 1))
fi
# pprof lives only on each service's internal profiling listener (608x),
# which no router targets and Compose does not publish. Through Traefik,
# /debug/pprof/ falls to the frontend's SPA fallback and the service prefixes
# reach main routers that 404 it; neither may ever answer with a profile.
# No router strips its prefix, so this only catches pprof mounted under a
# routed prefix; the per-service cmd/server tests guard the main routers.
# A service run outside Docker binds its pprof port on host loopback, which
# the port loop below would report: stop it before running this script.
for path in /debug/pprof/ "/debug/pprof/goroutine?debug=1" /api/debug/pprof/ \
  /auth/debug/pprof/ /ws/debug/pprof/ /api/v1/queue/debug/pprof/ /api/v1/presence/debug/pprof/; do
  body=$(curl -s --max-time 5 "$BASE$path" 2>/dev/null || true)
  if grep -qE 'Types of profiles available|goroutine profile:' <<<"$body"; then
    echo -e "  ${RED}✗${NC} GET $path serves pprof on the public entrypoint"
    FAIL=$((FAIL + 1))
  else
    echo -e "  ${GREEN}✓${NC} GET $path does not expose pprof"
    PASS=$((PASS + 1))
  fi
done
check     "GET /api/debug/pprof/ (game-server router)" 404 GET "/api/debug/pprof/"
for port in 6080 6081 6082 6083 6084 6085 6086 6087; do
  body=$(curl -s --max-time 2 "http://localhost:$port/debug/pprof/" 2>/dev/null || true)
  if grep -q 'Types of profiles available' <<<"$body"; then
    echo -e "  ${RED}✗${NC} pprof port $port is published on the host"
    FAIL=$((FAIL + 1))
  else
    echo -e "  ${GREEN}✓${NC} pprof port $port is not published on the host"
    PASS=$((PASS + 1))
  fi
done
echo ""

# -- unleash frontend API (same-origin /flags, file provider) -----------------
# /flags/* is rewritten to Unleash's read-only /api/frontend/*. The token is
# the one the frontend serves in /config.js, so this also checks that the
# frontend and Unleash agree on it.
echo "unleash frontend API (/flags):"
check     "GET /config.js (runtime config)" 200 GET "/config.js"
flags_token=$(curl -s "$BASE/config.js" 2>/dev/null | sed -n 's/.*"unleashFrontendToken":"\([^"]*\)".*/\1/p')
if [ -z "$flags_token" ]; then
  echo -e "  ${RED}✗${NC} /config.js carries no unleashFrontendToken"
  FAIL=$((FAIL + 1))
else
  echo -e "  ${GREEN}✓${NC} /config.js carries an unleashFrontendToken"
  PASS=$((PASS + 1))
fi
# The exact refusal depends on Unleash's auth mode; it must not serve flags.
# Without a token the frontend API must not serve flags, unless Unleash runs
# with AUTH_TYPE=none, as the compose stack does (docker-compose.services.yml):
# it then answers the frontend API without one, so only the token path below
# is checked there.
if [ "$(container_env unleash AUTH_TYPE)" = "none" ]; then
  echo "  - GET /flags (no token) skipped: Unleash runs with AUTH_TYPE=none"
  SKIP=$((SKIP + 1))
else
  noauth_body=$(curl -s -w '\n%{http_code}' "$BASE/flags" 2>/dev/null || true)
  if [ "$(printf '%s' "$noauth_body" | tail -n 1)" = "200" ] && printf '%s' "$noauth_body" | grep -q '"toggles"'; then
    echo -e "  ${RED}✗${NC} GET /flags (no token) serves flags"
    FAIL=$((FAIL + 1))
  else
    echo -e "  ${GREEN}✓${NC} GET /flags (no token) serves no flags"
    PASS=$((PASS + 1))
  fi
fi
flags_body=$(curl -s -w '\n%{http_code}' -H "Authorization: $flags_token" "$BASE/flags" 2>/dev/null || true)
if [ "$(printf '%s' "$flags_body" | tail -n 1)" = "200" ] && printf '%s' "$flags_body" | grep -q '"toggles"'; then
  echo -e "  ${GREEN}✓${NC} GET /flags with the frontend token returns toggles"
  PASS=$((PASS + 1))
else
  echo -e "  ${RED}✗${NC} GET /flags with the frontend token (got $(printf '%s' "$flags_body" | tail -n 1))"
  FAIL=$((FAIL + 1))
fi
# The rewrite always lands under /api/frontend, so the admin API stays off
# this path even with a token. Traefik cleans plain `..` segments before
# routing, so probe paths that still match /flags afterwards.
for path in /flags/api/admin/projects "/flags/%2e%2e/%2e%2e/api/admin/projects" /flags/admin; do
  admin_body=$(curl -s --path-as-is -H "Authorization: $flags_token" "$BASE$path" 2>/dev/null || true)
  if grep -qE '"projects"|<title>Unleash' <<<"$admin_body"; then
    echo -e "  ${RED}✗${NC} GET $path reaches the Unleash admin API or UI"
    FAIL=$((FAIL + 1))
  else
    echo -e "  ${GREEN}✓${NC} GET $path does not reach the Unleash admin API or UI"
    PASS=$((PASS + 1))
  fi
done
echo ""

# -- rate limits key on the visitor ---------------------------------------------
# Behind cloudflared every request comes from one peer address, so a rate
# limit without a source criterion gives every visitor one budget. Each one
# must key on Cf-Connecting-Ip, as the cluster's middlewares do. Read from the
# Traefik API (loopback only), so it covers labels and the file provider.
echo "rate limits (source criterion):"
TRAEFIK_API="http://127.0.0.1:59090/api"
limits=$(curl -s "$TRAEFIK_API/http/middlewares?per_page=1000" 2>/dev/null \
  | jq -r '.[] | select(.rateLimit != null) | "\(.name) \(.rateLimit.sourceCriterion.requestHeaderName // "none")"' 2>/dev/null || true)
if [ -z "$limits" ]; then
  echo -e "  ${RED}✗${NC} no rate limit middlewares found on $TRAEFIK_API"
  FAIL=$((FAIL + 1))
fi
while read -r name header; do
  [ -z "$name" ] && continue
  if [ "$header" = "Cf-Connecting-Ip" ]; then
    echo -e "  ${GREEN}✓${NC} $name keys on Cf-Connecting-Ip"
    PASS=$((PASS + 1))
  else
    echo -e "  ${RED}✗${NC} $name keys on $header, want Cf-Connecting-Ip"
    FAIL=$((FAIL + 1))
  fi
done <<<"$limits"
echo ""

# -- otel-collector (priority 200, monitoring profile only) --------------------
# /otlp is public: it caps the body (413) and rates per visitor (the rate
# limit is checked with the others above). Skipped when the collector is not
# running (make up-app without the monitoring profile).
if docker inspect otel-collector >/dev/null 2>&1; then
  echo "otel-collector (/otlp):"
  check_not "POST /otlp/v1/traces"       404 POST "/otlp/v1/traces"
  big_status=$(head -c 3000000 /dev/zero | curl -s -o /dev/null -w "%{http_code}" \
    -X POST -H "Content-Type: application/json" --data-binary @- "$BASE/otlp/v1/traces" 2>/dev/null || true)
  if [ "$big_status" = "413" ]; then
    echo -e "  ${GREEN}✓${NC} POST /otlp/v1/traces over 2 MiB is refused (413)"
    PASS=$((PASS + 1))
  else
    echo -e "  ${RED}✗${NC} POST /otlp/v1/traces over 2 MiB (expected 413, got $big_status)"
    FAIL=$((FAIL + 1))
  fi
  echo ""
fi

# -- frontend (priority 1) ----------------------------------------------------
echo "frontend (catchall /):"
check     "GET / (serves index.html)"     200 GET  "/"
echo ""
# -- response headers ------------------------------------------------------------
# Security headers come from the security-headers middleware (every route
# carries it), caching from nginx. The app page must always revalidate with a
# single Cache-Control and no Expires; a hashed asset is cached for a year.
# header_values prints every value of a response header, one per line.
header_values() {
  printf '%s' "$1" | tr -d '\r' | grep -i "^$2:" | sed 's/^[^:]*: *//' || true
}
check_header_eq() {
  local description="$1" headers="$2" name="$3" want="$4" got
  got=$(header_values "$headers" "$name")
  if [ "$got" = "$want" ]; then
    echo -e "  ${GREEN}✓${NC} $description"
    PASS=$((PASS + 1))
  else
    echo -e "  ${RED}✗${NC} $description (expected '$want', got '$got')"
    FAIL=$((FAIL + 1))
  fi
}
echo "response headers:"
for path in / /lobby /api/v1/games; do
  hdrs=$(curl -s -o /dev/null -D - "$BASE$path" 2>/dev/null || true)
  check_header_eq "GET $path X-XSS-Protection: 0" "$hdrs" "X-XSS-Protection" "0"
done
for path in / /lobby; do
  hdrs=$(curl -s -o /dev/null -D - "$BASE$path" 2>/dev/null || true)
  check_header_eq "GET $path has one Cache-Control" "$hdrs" "Cache-Control" "no-cache, no-store, must-revalidate"
  if [ -z "$(header_values "$hdrs" "Expires")" ]; then
    echo -e "  ${GREEN}✓${NC} GET $path has no Expires"
    PASS=$((PASS + 1))
  else
    echo -e "  ${RED}✗${NC} GET $path sends Expires ($(header_values "$hdrs" "Expires"))"
    FAIL=$((FAIL + 1))
  fi
done
asset=$(curl -s "$BASE/" 2>/dev/null | grep -o '/assets/[^"]*\.js' | head -1)
if [ -z "$asset" ]; then
  echo -e "  ${RED}✗${NC} no hashed asset found in the app page"
  FAIL=$((FAIL + 1))
else
  hdrs=$(curl -s -o /dev/null -D - "$BASE$asset" 2>/dev/null || true)
  check_header_eq "GET $asset is cached long-term" "$hdrs" "Cache-Control" "public, immutable, max-age=31536000"
fi
echo ""

# -- Summary -------------------------------------------------------------------
TOTAL=$((PASS + FAIL))
echo "Results: $PASS/$TOTAL passed, $SKIP skipped"
if [ "$FAIL" -gt 0 ]; then
  echo -e "${RED}$FAIL test(s) failed${NC}"
fi

if [ "$FAIL" -gt 0 ]; then
  exit 1
fi
