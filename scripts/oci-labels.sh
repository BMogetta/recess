#!/usr/bin/env bash
# oci-labels.sh: print the standard OCI image labels for one image, one
# key=value per line, the format docker/build-push-action takes in `labels:`.
#
# Usage: scripts/oci-labels.sh <component> <version> <revision> [created]
#   component  game-server, auth-service, ..., frontend or db-migrate
#   version    release version (v1.2.3) or another build identifier (sha-abc1234)
#   revision   full commit sha
#   created    RFC 3339 build time; defaults to now (UTC)
#
# Local compose builds set the same labels in docker-compose*.yml; keep the
# descriptions there in sync with this table.
set -euo pipefail

if [ "$#" -lt 3 ]; then
  echo "usage: $0 <component> <version> <revision> [created]" >&2
  exit 2
fi

component="$1"
version="$2"
revision="$3"
created="${4:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}"

case "$component" in
  game-server)          description="Recess game engine, lobby, sessions and bots" ;;
  auth-service)         description="Recess GitHub OAuth login and JWT issuance" ;;
  user-service)         description="Recess profiles, friends, moderation and settings" ;;
  chat-service)         description="Recess room chat and direct messages" ;;
  ws-gateway)           description="Recess WebSocket hub for real-time fan-out" ;;
  rating-service)       description="Recess ELO/MMR ratings and leaderboards" ;;
  match-service)        description="Recess ranked matchmaking queue" ;;
  notification-service) description="Recess in-app notifications" ;;
  frontend)             description="Recess web client (React, served by nginx)" ;;
  db-migrate)           description="Recess database migrations and seed runner" ;;
  *)
    echo "oci-labels.sh: unknown component '$component'" >&2
    exit 1
    ;;
esac

cat <<LABELS
org.opencontainers.image.title=recess-${component}
org.opencontainers.image.description=${description}
org.opencontainers.image.version=${version}
org.opencontainers.image.revision=${revision}
org.opencontainers.image.source=https://github.com/BMogetta/recess
org.opencontainers.image.created=${created}
LABELS
