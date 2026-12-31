#!/bin/bash
set -e

# Runs after every SQL migration (sorted after the *.up.sql files, before
# 999_apply_dev_seed.sh). docker-compose only: k8s never sees this file
# (.sh files are excluded from the migrator image via shared/db/.dockerignore).
#
# The superuser ran the migrations, so it owns every object here, as the
# migrations owner role does in the cluster. This script creates the login
# roles the services connect with, one per service, each a member of the
# group role that 030_service_roles.up.sql granted its tables to. A service
# password falls back to RECESS_DB_PASSWORD when its own variable is unset.
#
# claude_mcp_ro is a read-only login for local tooling (Postgres MCP,
# Grafana): pg_read_all_data reads every table, now and after later
# migrations, and writes nothing. It is cluster-wide, so 000 closes the
# unleash database to roles other than its owner.

# Checked here: a failure inside the $(pw ...) substitutions below would not
# stop the script, and the roles would get an empty password.
: "${RECESS_DB_PASSWORD:?RECESS_DB_PASSWORD is not set}"

pw() {
  local v="${1}_DB_PASSWORD"
  printf '%s' "${!v:-$RECESS_DB_PASSWORD}"
}

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname recess \
  -v game_pw="$(pw GAME_SERVER)" \
  -v auth_pw="$(pw AUTH_SERVICE)" \
  -v user_pw="$(pw USER_SERVICE)" \
  -v chat_pw="$(pw CHAT_SERVICE)" \
  -v rating_pw="$(pw RATING_SERVICE)" \
  -v notification_pw="$(pw NOTIFICATION_SERVICE)" \
  -v mcp_pw="${CLAUDE_MCP_RO_PASSWORD:-claude_ro}" <<-'EOSQL'
    CREATE ROLE game_server          LOGIN PASSWORD :'game_pw'         IN ROLE svc_game;
    CREATE ROLE auth_service         LOGIN PASSWORD :'auth_pw'         IN ROLE svc_auth;
    CREATE ROLE user_service         LOGIN PASSWORD :'user_pw'         IN ROLE svc_user;
    CREATE ROLE chat_service         LOGIN PASSWORD :'chat_pw'         IN ROLE svc_chat;
    CREATE ROLE rating_service       LOGIN PASSWORD :'rating_pw'       IN ROLE svc_rating;
    CREATE ROLE notification_service LOGIN PASSWORD :'notification_pw' IN ROLE svc_notification;

    CREATE ROLE claude_mcp_ro LOGIN PASSWORD :'mcp_pw' IN ROLE pg_read_all_data;
EOSQL
