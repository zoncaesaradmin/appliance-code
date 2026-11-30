#!/bin/sh
# Create the geodata database on the shared PostGIS server. The image superuser
# is the control-plane role. geo is not a superuser and cannot read controlplane.
set -eu
until pg_isready -U "$POSTGRES_USER" -d "$POSTGRES_DB"; do
  sleep 2
done
psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" \
  -v geouser="$GEO_DB_USER" -v geopass="$GEO_DB_PASSWORD" -v geodb="$GEO_DB_NAME" <<'SQL'
SELECT format('CREATE ROLE %I LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT PASSWORD %L', :'geouser', :'geopass')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = :'geouser') \gexec
SELECT format('ALTER ROLE %I WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT PASSWORD %L', :'geouser', :'geopass') \gexec
SELECT format('CREATE DATABASE %I OWNER %I', :'geodb', :'geouser')
WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = :'geodb') \gexec
SQL
psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$GEO_DB_NAME" -c "CREATE EXTENSION IF NOT EXISTS postgis"
psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$GEO_DB_NAME" -c "CREATE EXTENSION IF NOT EXISTS pgcrypto"
psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "REVOKE CONNECT ON DATABASE \"${POSTGRES_DB}\" FROM PUBLIC"
psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$GEO_DB_NAME" -c "REVOKE CONNECT ON DATABASE \"${GEO_DB_NAME}\" FROM PUBLIC"
