#!/bin/sh
# Работает только с новой БД. Существующую БД не перезаписывает.
set -eu
name=idf_check_$(date +%Y%m%d%H%M%S)_$$
createdb -U idf_owner "$name"
pg_restore -U idf_owner --single-transaction --exit-on-error --no-owner --no-acl --no-publications --dbname="$name"
psql -v ON_ERROR_STOP=1 -U idf_owner -d "$name" -c 'SELECT current_database(), (SELECT count(*) FROM trip_trips) AS trips, (SELECT count(*) FROM trip_visits) AS visits, (SELECT max(version_id) FROM goose_db_version) AS schema_version;'
