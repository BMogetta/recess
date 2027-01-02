.PHONY: up up-app up-all up-prod up-test down build seed-test test test-one test-flags test-ui test-go patch-coverage bench-bots test-routing check-migrations migrate check-compose-ports check-redis-restart check-alerts smoke-test check-i18n logs ps clean clean-test gen-types gen-proto gen-keys grafana-mcp-token mcp-setup setup lint version claude claude-prod

# ── Build metadata ────────────────────────────────────────────────────────────

# Frontend build version: nearest frontend-v* tag + commits ahead + short SHA,
# with a -dirty suffix for uncommitted changes (e.g. v0.4.1-3-gabc1234-dirty).
# Passed to the frontend image build and the dev container as VITE_APP_VERSION,
# the name vite.config.ts reads, and shown in the VersionBadge component.
# Release images get the release tag from release.yml instead.
VITE_APP_VERSION ?= $(shell git describe --tags --match 'frontend-v*' --long --dirty --always 2>/dev/null | sed 's/^frontend-//')
export VITE_APP_VERSION

# OCI image labels for local compose builds (see the x-oci-labels block in
# docker-compose*.yml): one git-derived version per component, the commit
# and the build time. Override any of them on the command line.
component_version = $(shell git describe --tags --match '$(1)-v*' --long --dirty --always 2>/dev/null | sed 's/^$(1)-//')
OCI_REVISION ?= $(shell git rev-parse HEAD 2>/dev/null)
OCI_CREATED ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
OCI_VERSION_GAME_SERVER ?= $(call component_version,game-server)
OCI_VERSION_AUTH_SERVICE ?= $(call component_version,auth-service)
OCI_VERSION_USER_SERVICE ?= $(call component_version,user-service)
OCI_VERSION_CHAT_SERVICE ?= $(call component_version,chat-service)
OCI_VERSION_WS_GATEWAY ?= $(call component_version,ws-gateway)
OCI_VERSION_RATING_SERVICE ?= $(call component_version,rating-service)
OCI_VERSION_MATCH_SERVICE ?= $(call component_version,match-service)
OCI_VERSION_NOTIFICATION_SERVICE ?= $(call component_version,notification-service)
BUILD_METADATA_VARS = VITE_APP_VERSION OCI_REVISION OCI_CREATED \
	OCI_VERSION_GAME_SERVER OCI_VERSION_AUTH_SERVICE OCI_VERSION_USER_SERVICE \
	OCI_VERSION_CHAT_SERVICE OCI_VERSION_WS_GATEWAY OCI_VERSION_RATING_SERVICE \
	OCI_VERSION_MATCH_SERVICE OCI_VERSION_NOTIFICATION_SERVICE
# Expand once: exported recursive variables would rerun git for every recipe line.
$(foreach v,$(BUILD_METADATA_VARS),$(eval $(v) := $($(v))))
export $(BUILD_METADATA_VARS)

version:
	@echo $(VITE_APP_VERSION)

# ── Docker ────────────────────────────────────────────────────────────────────

networks:
	docker network create app_network 2>/dev/null || true
	docker network create data_network 2>/dev/null || true
	docker network create monitoring_network 2>/dev/null || true
	docker network create proxy_network 2>/dev/null || true

up: networks
	docker compose up --build -d

up-app: networks
	docker compose --profile app up --build -d

up-all: networks
	docker compose --profile app --profile monitoring up --build -d

up-prod: networks
	@ENV_FILE=$$( [ -f .env.prod ] && echo .env.prod || echo .env ); \
	set -a; [ -f $$ENV_FILE ] && . ./$$ENV_FILE; set +a; \
	test -n "$$CLOUDFLARE_TUNNEL_TOKEN" || { \
	  echo "CLOUDFLARE_TUNNEL_TOKEN is required for up-prod (see docs/infrastructure/docker.md#production-profile)"; \
	  exit 1; \
	}; \
	echo "Using env file: $$ENV_FILE"; \
	docker compose --env-file $$ENV_FILE -f docker-compose.yml -f docker-compose.services.yml -f docker-compose.monitoring.yml --profile production --profile app --profile monitoring up -d --build

# auth-service signing in OpenBao transit instead of JWT_SIGNING_KEY, with
# the app profile (docs/security.md, "Trying it locally"). openbao-init sets
# OpenBao up and prints the transit key's public half; every service then
# starts with it appended to JWT_PUBLIC_KEYS from .env (a shell value wins
# over .env in Compose interpolation), so they all accept its tokens.
OPENBAO_COMPOSE = docker compose -f docker-compose.yml -f docker-compose.override.yml -f docker-compose.openbao.yml --profile app --profile openbao
up-openbao: networks
	@set -a; [ -f .env ] && . ./.env; set +a; \
	pub=$$($(OPENBAO_COMPOSE) run --rm -T openbao-init | sed -n 's/^JWT_PUBLIC_KEY=//p' | tail -n 1); \
	test -n "$$pub" || { echo "openbao-init did not report the transit public key"; exit 1; }; \
	JWT_PUBLIC_KEYS="$${JWT_PUBLIC_KEYS:+$$JWT_PUBLIC_KEYS,}$$pub" $(OPENBAO_COMPOSE) up --build -d

# PREBUILT=1 skips every image build in up-test and seed-test: the images
# (recess-<service>:latest, recess-seed-test) must already be loaded. The E2E
# workflow builds them in parallel jobs and loads them before booting.
#
# Otherwise up-test builds first, at most UP_TEST_BUILD_JOBS images at a time:
# building all nine at once runs a Docker VM with about 8 GB out of memory.
# The limit goes through `compose --parallel`, which Compose passes to
# `buildx bake --jobs` (Compose v5.7.0+ with buildx v0.38.0+; older
# bake-based versions ignore the limit). It is set on the build step only, so
# starting the containers keeps full parallelism.
UP_TEST_BUILD_JOBS ?= 2

# SERVICES="frontend user-service" rebuilds and restarts only those services
# (--no-deps), with the same test-mode environment and the build metadata
# above. Use it instead of a raw `docker compose up --build <service>`, which
# skips VITE_APP_VERSION (the version badge then reads "unknown") and the OCI
# version labels.
UP_TEST_ONLY = $(if $(strip $(SERVICES)),--no-deps $(SERVICES))

# RANKED_GAME_ID is pinned because the ranked e2e specs play TicTacToe, while
# .env.example sets it to rootaccess for normal dev.
# BOT_MOVE_DELAY_MIN/MAX keep the normal bot pacing (5 to 10 s against a
# human) so a play-test stack feels like production. The E2E workflow passes
# 1200ms / 1800ms so specs that play full games against bots stay within
# their timeouts; do the same to run them locally (docs/testing.md).
BOT_MOVE_DELAY_MIN ?= 5s
BOT_MOVE_DELAY_MAX ?= 10s
UP_TEST_ENV = TRAEFIK_HTTPS_BIND=127.0.0.1:58443 TEST_MODE=true RANKED_GAME_ID=tictactoe RATE_LIMIT_AVG=9999 RATE_LIMIT_BURST=9999 PLAYER_RATE_LIMITS=off MATCHMAKER_TICK_INTERVAL=1s MATCHMAKER_SPREAD_PER_SEC=20 BOT_MOVE_DELAY_MIN=$(BOT_MOVE_DELAY_MIN) BOT_MOVE_DELAY_MAX=$(BOT_MOVE_DELAY_MAX)
UP_TEST_COMPOSE = docker compose -f docker-compose.yml --profile app
up-test: networks
	$(if $(PREBUILT),,$(UP_TEST_ENV) $(UP_TEST_COMPOSE) --parallel $(UP_TEST_BUILD_JOBS) build $(SERVICES))
	$(UP_TEST_ENV) $(UP_TEST_COMPOSE) up --no-build -d $(UP_TEST_ONLY)

# Compose flags shared by all targets that touch prod / multi-file configs.
# Must match up-prod so that down/reset see the same project config hash and
# actually kill containers that up-prod created. Without this, the include:
# directive in docker-compose.yml creates a different project view vs the
# explicit -f list, and containers survive a down.
COMPOSE_ALL = -f docker-compose.yml -f docker-compose.services.yml -f docker-compose.monitoring.yml --profile production --profile app --profile monitoring

# Stop all services and remove containers.
down:
	docker compose $(COMPOSE_ALL) down
	$(OPENBAO_COMPOSE) down

# Rebuild all images without starting.
build:
	docker compose $(COMPOSE_ALL) build

# Show running containers.
ps:
	docker compose $(COMPOSE_ALL) ps

# Tail logs for all services.
logs:
	docker compose $(COMPOSE_ALL) logs -f

# Hard reset — removes all containers, volumes, images and networks for this project.
# WARNING: wipes the database.
reset:
	docker compose $(COMPOSE_ALL) down -v --rmi local --remove-orphans
	docker network rm app_network data_network monitoring_network proxy_network 2>/dev/null || true

# ── Database ──────────────────────────────────────────────────────────────────

# Create test players for Playwright and save their IDs.
# Runs seed-test binary inside a temporary container on data_network
# so it can reach postgres without exposing any ports. It writes fixtures
# across several services' tables, so it connects as the superuser (the
# role that owns the schema in compose), like the dev seed.
# Requires: make up-test first. PREBUILT=1 reuses a loaded recess-seed-test.
# Output: frontend/tests/e2e/.players.json
seed-test:
	@mkdir -p frontend/tests/e2e
	$(if $(PREBUILT),,docker build -t recess-seed-test tools/seed-test)
	docker run --rm \
		--network data_network \
		-e DATABASE_URL=postgres://postgres:$${POSTGRES_PASSWORD:-recess}@postgres:5432/recess?sslmode=disable \
		recess-seed-test \
	> frontend/tests/e2e/.players.json
	@echo "Test players created:"
	@cat frontend/tests/e2e/.players.json

# ── Tests ─────────────────────────────────────────────────────────────────────

# Run Go tests in every go.work module. The repo root is not a module, so a
# bare `go test ./...` there fails; expand each module path instead.
# Extra flags: make test-go GOTEST_FLAGS="-race -count=1"
# Testcontainers-based tests skip without Docker and fail under CI
# (TESTUTIL_DOCKER, docs/testing.md).
GOTEST_FLAGS ?=
test-go:
	go test $(GOTEST_FLAGS) $$(go list -m -f '{{.Path}}/...')

# Estimate codecov/patch before pushing (docs/testing.md, "Patch coverage
# before pushing"): tests the Go packages the branch changes against the merge
# base with origin/main and fails below the target. The tool is its own small
# module outside go.work, hence GOWORK=off.
#   make patch-coverage [TARGET=80] [BASE=origin/main] [CONTAINERS=auto|on|off]
# Plain `=` so only the command line sets them, not a TARGET or BASE that the
# environment has for another tool.
TARGET =
BASE = origin/main
CONTAINERS = auto
patch-coverage:
	@GOWORK=off go run -C scripts/patchcoverage . -base "$(BASE)" -target "$(TARGET)" \
		-containers "$(CONTAINERS)" -gotestflags "$(GOTEST_FLAGS)"

# Benchmark bot configurations for one game (docs/testing.md, "Bot benchmark").
# Writes benchmarks/bots/<game>/<date>-<sha>.json and regenerates the charts
# and benchmarks/bots/README.md. Not run in CI: a run takes minutes.
#   make bench-bots GAME=borderwatch [CONFIG=path/to/config.json] [WORKERS=4]
CONFIG ?= benchmarks/bots/configs/$(GAME).json
WORKERS ?= 4
bench-bots:
	@test -n "$(GAME)" || { echo "usage: make bench-bots GAME=<game> [CONFIG=file] [WORKERS=n]"; exit 2; }
	cd services/game-server && go run ./cmd/botbench run -game $(GAME) \
		-config $(abspath $(CONFIG)) -workers $(WORKERS) -out $(CURDIR)/benchmarks/bots

# Fail when a compose service publishes a host port without a loopback address.
# Needs docker compose (config only) and jq; also part of make lint and CI.
check-compose-ports:
	@bash scripts/check-compose-ports.sh

# Apply the full shared/db migration chain on fresh Postgres via the production
# migrator image and the docker-compose initdb path, then diff the schemas.
# Requires only Docker. Same check as the "DB migration chain" CI job.
check-migrations:
	@bash scripts/check-migrations.sh

# Apply the migrations a running local database does not have yet (a volume
# created before a new migration), with the cluster's migrator, instead of
# make reset. Safe to run twice. PG_CONTAINER, PG_DB and BASELINE: see
# scripts/migrate-local.sh.
migrate:
	@bash scripts/migrate-local.sh

# Check the Prometheus config and alert rules, run the rule unit tests and
# check the Alertmanager config, with promtool and amtool from pinned
# images (needs Docker). CI runs it in the Alert rules job.
check-alerts:
	@bash scripts/check-alerts.sh

# Restart the compose redis as a standalone container and check it comes back
# (needs Docker; touches no compose project). Also part of the CI Validate Compose job.
check-redis-restart:
	@bash scripts/check-redis-restart.sh

# Verify Traefik routes reach the correct services.
# Requires: make up-app first.
test-routing:
	@bash scripts/test-routing.sh

# Verify the Unleash seeder reconciles state from infra/unleash/*.json.
# Requires: make up-app first (unleash must be healthy).
test-unleash-seed:
	@docker run --rm --network data_network \
	  -e UNLEASH_URL=http://unleash:4242/api \
	  -e UNLEASH_TOKEN='*:*.unleash-insecure-api-token' \
	  -v "$(PWD)/infra/unleash:/seed:ro" \
	  alpine:3.20 sh -c "apk add --no-cache curl jq >/dev/null && /seed/seed_test.sh"

# Fast API-level smoke test with curl (~5s). Validates core flows without Playwright.
# Requires: make up-test && make seed-test first.
smoke-test:
	@bash scripts/smoke-test.sh

# Run all Playwright tests, the feature flag specs last (see docs/testing.md).
# Requires: make up-test && make seed-test first.
test:
	@if [ ! -f frontend/tests/e2e/.players.json ]; then \
		echo "Error: run 'make seed-test' first"; exit 1; \
	fi
	cd frontend && E2E_FLAG_SPECS=1 npx playwright test

# Run only the feature flag specs (they flip Unleash flags on the stack).
# Requires: make up-test && make seed-test first.
test-flags:
	@if [ ! -f frontend/tests/e2e/.players.json ]; then \
		echo "Error: run 'make seed-test' first"; exit 1; \
	fi
	cd frontend && E2E_FLAG_SPECS=1 npx playwright test --project=setup

# Run a single Playwright test by name (partial match).
# Usage: make test-one NAME="turn timeout ends the game"
test-one:
	@if [ ! -f frontend/tests/e2e/.players.json ]; then \
		echo "Error: run 'make seed-test' first"; exit 1; \
	fi
	cd frontend && npx playwright test --grep "$(NAME)"

# Open Playwright UI mode for interactive test development.
test-ui:
	@if [ ! -f frontend/tests/e2e/.players.json ]; then \
		echo "Error: run 'make seed-test' first"; exit 1; \
	fi
	cd frontend && npx playwright test --ui

# ── Cleanup ───────────────────────────────────────────────────────────────────

# Remove test auth state and player fixtures.
clean-test:
	rm -rf frontend/tests/e2e/.auth frontend/tests/e2e/.players.json

# Remove all docker volumes (wipes the database).
clean:
	docker compose --profile app --profile monitoring --profile production down -v

# ── i18n ──────────────────────────────────────────────────────────────────

# Check that all locale files have matching keys.
check-i18n:
	@node scripts/check-i18n.mjs

# ── API Types ─────────────────────────────────────────────────────────────────

# Generate TypeScript types from JSON Schema definitions.
# Source of truth for request/response DTOs shared between Go and TS.
# Run this after adding or modifying shared/schemas/*.json.
gen-types:
	@node scripts/gen-schema-zod.mjs

# Regenerate all protobuf Go stubs from .proto definitions.
# Requires: protoc 3.12.4 (exact — version leaks into generated-file
# headers), protoc-gen-go v1.36.x, protoc-gen-go-grpc v1.6.x.
# CI pins all three in .github/workflows/ci.yml; mismatches cause
# Schema Drift failures with phantom diffs in shared/proto/**/*.pb.go.
# Install locally with:
#   # protoc (install from GitHub release — distro packages drift):
#   curl -sSL -o /tmp/protoc.zip \
#     https://github.com/protocolbuffers/protobuf/releases/download/v3.12.4/protoc-3.12.4-linux-x86_64.zip
#   sudo unzip -o -d /usr/local /tmp/protoc.zip 'bin/*' 'include/*'
#   go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.11
#   go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.1
gen-proto:
	@for proto in shared/proto/*/v1/*.proto; do \
		echo "  $$proto"; \
		protoc --go_out=. --go_opt=paths=source_relative \
		       --go-grpc_out=. --go-grpc_opt=paths=source_relative \
		       -I. "$$proto"; \
	done
	@echo "✓ Protobuf stubs regenerated"

# ── Setup ─────────────────────────────────────────────────────────────────────

# Write a local token keypair (JWT_SIGNING_KEY, JWT_PUBLIC_KEYS) and seed
# (AUTH_KEY_SEED) into the gitignored .env. Keeps keys already set unless
# FORCE=1. Never prints the values. ENV_FILE=.env.prod targets another file.
gen-keys:
	@bash scripts/gen-auth-keys.sh $(or $(ENV_FILE),.env)

# Create the Viewer service account claude-mcp in the local Grafana (make
# up-all) and write its token into .env as GRAFANA_MCP_TOKEN, for the Grafana
# MCP server in .mcp.json. Idempotent; FORCE=1 mints a new token. Never prints
# the token. ENV_FILE=.env.prod targets another file.
grafana-mcp-token:
	@bash scripts/grafana-mcp-token.sh $(or $(ENV_FILE),.env)

# Prepare Claude Code's MCP servers (.mcp.json) against a running local stack:
# the Grafana token (grafana-mcp-token), the Postgres and Redis MCP passwords
# in .env (dev defaults, existing values kept), tools/mcp-game dependencies,
# then a connectivity check of Grafana, Postgres, Redis and the app URL. Never
# prints a secret. ENV_FILE=.env.prod targets another file. Follow it with
# make claude.
mcp-setup:
	@bash scripts/mcp-setup.sh $(or $(ENV_FILE),.env)

# Verify that all required tools are installed.
setup:
	@echo "Checking required tools..."
	@fail=0; \
	check() { \
		if command -v $$1 >/dev/null 2>&1; then \
			printf "  %-20s ✓ %s\n" "$$1" "$$($$1 $$2 2>&1 | head -1)"; \
		else \
			printf "  %-20s ✗ missing\n" "$$1"; \
			fail=1; \
		fi; \
	}; \
	check go version; \
	check node --version; \
	check npm --version; \
	check docker --version; \
	check docker compose version 2>/dev/null || check docker-compose --version; \
	check jq --version; \
	check openssl version; \
	check golangci-lint --version; \
	echo ""; \
	echo "Code generation (required for make gen-types / gen-proto):"; \
	check protoc --version; \
	check protoc-gen-go --version; \
	check protoc-gen-go-grpc --version; \
	echo ""; \
	echo "Optional:"; \
	check npx --version; \
	check uvx --version; \
	echo ""; \
	if [ "$$fail" = "1" ]; then \
		echo "Some required tools are missing. Install them and re-run make setup."; \
		exit 1; \
	else \
		echo "All required tools installed."; \
	fi
	@echo ""
	@echo "Installing frontend dependencies..."
	@cd frontend && npm install
	@echo ""
	@echo "Installing MCP game-server tool dependencies..."
	@cd tools/mcp-game && npm install
	@echo ""
	@echo "Pre-fetching the MCP servers of .mcp.json (the first download outlasts Claude Code's connect timeout)..."
	@uvx mcp-grafana@2.10.0 --help >/dev/null 2>&1 || echo "  warning: could not fetch mcp-grafana"
	@uvx redis-mcp-server@0.5.1 --help >/dev/null 2>&1 || echo "  warning: could not fetch redis-mcp-server"
	@npx -y -p @modelcontextprotocol/server-postgres@0.6.2 true >/dev/null 2>&1 || echo "  warning: could not fetch server-postgres"

# ── Lint ──────────────────────────────────────────────────────────────────────

# Run the same linters as CI and fail on any error: golangci-lint in every
# go.work module, then Biome check and the CSS rules script on the frontend,
# then the compose ports check.
GOLANGCI_LINT_VERSION := 2.14.0

lint:
	@command -v golangci-lint >/dev/null 2>&1 || { \
		echo "golangci-lint not found: install v$(GOLANGCI_LINT_VERSION) (same as CI)"; exit 1; }
	@golangci-lint --version | grep -q " $(GOLANGCI_LINT_VERSION) " || \
		echo "warning: CI uses golangci-lint v$(GOLANGCI_LINT_VERSION), found: $$(golangci-lint --version | head -1)"
	@fail=0; \
	for dir in $$(go list -m -f '{{.Dir}}'); do \
		echo "=== golangci-lint: $$(basename "$$dir")"; \
		(cd "$$dir" && golangci-lint run ./...) || fail=1; \
	done; \
	echo "=== Biome check: frontend"; \
	(cd frontend && npx @biomejs/biome check ./src) || fail=1; \
	echo "=== Type check: frontend tests"; \
	(cd frontend && npm run --silent typecheck:tests) || fail=1; \
	echo "=== CSS rules: frontend"; \
	node scripts/check-css-rules.mjs || fail=1; \
	echo "=== Compose ports: loopback only"; \
	bash scripts/check-compose-ports.sh || fail=1; \
	exit $$fail
# ── Claude Code launchers ─────────────────────────────────────────────────────
#
# Source the appropriate env file into the subshell, then exec claude. The MCP
# servers defined in .mcp.json can then interpolate ${VAR} references
# (postgres/redis passwords, Grafana token, etc.) from that env.
#
#   make claude       → loads .env      (dev: recess/recess creds)
#   make claude-prod  → loads .env.prod (prod: whatever you set)

claude:
	@test -f .env || { echo ".env not found — copy from .env.example first"; exit 1; }
	@set -a; . ./.env; set +a; exec claude

claude-prod:
	@test -f .env.prod || { echo ".env.prod not found — copy from .env.example first"; exit 1; }
	@set -a; . ./.env.prod; set +a; exec claude
