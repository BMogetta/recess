#!/bin/bash
set -e

# This script runs once during postgres first initialization (docker-entrypoint-initdb.d).
# It creates the unleash database and its user. The recess database is
# already created by POSTGRES_DB=recess and stays owned by the superuser,
# which runs the migrations; the service login roles are created after them
# by 998_grant_permissions.sh.

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname postgres <<-EOSQL
    -- Unleash user and database (feature flags)
    CREATE USER unleash WITH PASSWORD '${UNLEASH_DB_PASSWORD}';
    CREATE DATABASE unleash OWNER unleash;
    GRANT ALL PRIVILEGES ON DATABASE unleash TO unleash;
    -- Only its owner connects (it holds Unleash API tokens): the read-only
    -- tooling role from 998 reads every database it can connect to.
    REVOKE CONNECT ON DATABASE unleash FROM PUBLIC;
EOSQL
