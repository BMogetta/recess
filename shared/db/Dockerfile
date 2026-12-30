# =============================================================================
# recess-db-migrate — bundled migrator + seed runner
# =============================================================================
# Stage 1: pull the official golang-migrate binary (no build, just COPY).
# Stage 2: alpine + psql client + bundled migrations + seeds + entrypoint.
#
# Build context: ./shared/db (so COPY . . brings migrations/ + seeds/).
# Built and pushed by .github/workflows/db-migrate-image.yml on changes
# under shared/db/**.
#
# Image is consumed by the ArgoCD-managed Job at
#   recess-deploy/infra/k8s/data/db-migrations/job.yaml
# with sync-wave -10 so it runs before service Apps on every sync.
# `migrate up` is idempotent (tracks state in `schema_migrations` table),
# so re-runs on every sync are safe no-ops when there's nothing pending.

# Stage 1: extract migrate binary. Multi-arch image — let buildkit resolve
# the manifest matching $TARGETPLATFORM (arm64 on the Pi). Pinning to
# $BUILDPLATFORM here was a bug: it pulled the runner-native amd64 binary
# even when targeting arm64, producing "exec format error" at runtime.
FROM migrate/migrate:v4.20.1@sha256:76cc2074cb6642631f34a898ced71e6aeaa6b1a4d78c4daa743275a22e0c5be7 AS migrate-bin

# Stage 2: minimal runtime with psql + the migrate binary.
FROM alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
# Alpine 3.25 ships client majors 17 to 19 only. psql 17 works against the
# Postgres 16 server; move it with the server major.
RUN apk --no-cache add postgresql17-client bash ca-certificates
COPY --from=migrate-bin /usr/local/bin/migrate /usr/local/bin/migrate

WORKDIR /work
# Only DDL .up.sql files end up in /migrations — the .sh init scripts
# (000_init-databases, 998_grant_permissions, 999_apply_dev_seed) are
# docker-compose-only and excluded by .dockerignore.
COPY migrations/*.up.sql /migrations/
COPY seeds/ /seeds/
COPY entrypoint.sh /usr/local/bin/recess-db-migrate
RUN chmod +x /usr/local/bin/recess-db-migrate

# Runs as nobody so the Job can use a restricted security context.
USER 65534:65534

ENTRYPOINT ["/usr/local/bin/recess-db-migrate"]
