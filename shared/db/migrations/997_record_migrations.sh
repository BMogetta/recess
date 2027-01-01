#!/bin/bash
set -e

# Runs after every SQL migration (sorted before 998 and 999). docker-compose
# only, like the other .sh files here: the migrator image excludes them.
#
# The initdb path applies the *.up.sql files with psql, which keeps no
# history. Recording the newest applied version in golang-migrate's own table
# lets `make migrate` later apply only the migrations added after this
# volume was created, with the same tool the cluster uses.

latest=$(find /docker-entrypoint-initdb.d -maxdepth 1 -name '*.up.sql' -exec basename {} \; | sort | tail -1)
if [ -z "$latest" ]; then
  echo "No *.up.sql migrations found; nothing to record."
  exit 0
fi
version=$((10#${latest%%_*}))

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname recess <<-EOSQL
    CREATE TABLE IF NOT EXISTS schema_migrations (
        version bigint NOT NULL PRIMARY KEY,
        dirty boolean NOT NULL
    );
    TRUNCATE schema_migrations;
    INSERT INTO schema_migrations (version, dirty) VALUES ($version, false);
EOSQL
echo "Recorded schema_migrations at version $version ($latest)."
