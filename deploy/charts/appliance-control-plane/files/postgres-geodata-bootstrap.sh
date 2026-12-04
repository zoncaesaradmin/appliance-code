#!/bin/sh
# Create the geodata database on the shared PostGIS server. The image superuser
# is the control-plane role. geo is not a superuser and cannot read controlplane.
set -eu

bootstrap_geodata() {
  pg_isready -U "$POSTGRES_USER" -d "$POSTGRES_DB" || return 1
  psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" \
    -v geouser="${GEO_DB_USER:-}" -v geopass="${GEO_DB_PASSWORD:-}" -v geodb="${GEO_DB_NAME:-}" \
    -v provideruser="${PROVIDER_DB_USER:-}" -v providerpass="${PROVIDER_DB_PASSWORD:-}" -v providerdb="${PROVIDER_DB_NAME:-}" \
    -v offeringuser="${OFFERING_DB_USER:-}" -v offeringpass="${OFFERING_DB_PASSWORD:-}" -v offeringdb="${OFFERING_DB_NAME:-}" <<'SQL' || return 1
SELECT format('CREATE ROLE %I LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT PASSWORD %L', :'geouser', :'geopass')
WHERE :'geouser' <> '' AND NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = :'geouser') \gexec
SELECT format('ALTER ROLE %I WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT PASSWORD %L', :'geouser', :'geopass')
WHERE :'geouser' <> '' \gexec
SELECT format('CREATE DATABASE %I OWNER %I', :'geodb', :'geouser')
WHERE :'geodb' <> '' AND NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = :'geodb') \gexec
SELECT format('CREATE ROLE %I LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT PASSWORD %L', :'provideruser', :'providerpass')
WHERE :'provideruser' <> '' AND NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = :'provideruser') \gexec
SELECT format('ALTER ROLE %I WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT PASSWORD %L', :'provideruser', :'providerpass')
WHERE :'provideruser' <> '' \gexec
SELECT format('CREATE DATABASE %I OWNER %I', :'providerdb', :'provideruser')
WHERE :'providerdb' <> '' AND NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = :'providerdb') \gexec
SELECT format('CREATE ROLE %I LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT PASSWORD %L', :'offeringuser', :'offeringpass')
WHERE :'offeringuser' <> '' AND NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = :'offeringuser') \gexec
SELECT format('ALTER ROLE %I WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT PASSWORD %L', :'offeringuser', :'offeringpass')
WHERE :'offeringuser' <> '' \gexec
SELECT format('CREATE DATABASE %I OWNER %I', :'offeringdb', :'offeringuser')
WHERE :'offeringdb' <> '' AND NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = :'offeringdb') \gexec
SQL
  if [ -n "${GEO_DB_NAME:-}" ]; then psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$GEO_DB_NAME" -c "CREATE EXTENSION IF NOT EXISTS postgis" || return 1; fi
  if [ -n "${GEO_DB_NAME:-}" ]; then psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$GEO_DB_NAME" -c "CREATE EXTENSION IF NOT EXISTS pgcrypto" || return 1; fi
  if [ -n "${PROVIDER_DB_NAME:-}" ]; then psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$PROVIDER_DB_NAME" -c "CREATE EXTENSION IF NOT EXISTS pgcrypto" || return 1; fi
  if [ -n "${OFFERING_DB_NAME:-}" ]; then psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$OFFERING_DB_NAME" -c "CREATE EXTENSION IF NOT EXISTS pgcrypto" || return 1; fi
  psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "REVOKE CONNECT ON DATABASE \"${POSTGRES_DB}\" FROM PUBLIC" || return 1
  if [ -n "${GEO_DB_NAME:-}" ]; then psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$GEO_DB_NAME" -c "REVOKE CONNECT ON DATABASE \"${GEO_DB_NAME}\" FROM PUBLIC" || return 1; fi
  if [ -n "${PROVIDER_DB_NAME:-}" ]; then psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$PROVIDER_DB_NAME" -c "REVOKE CONNECT ON DATABASE \"${PROVIDER_DB_NAME}\" FROM PUBLIC" || return 1; fi
  if [ -n "${OFFERING_DB_NAME:-}" ]; then psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$OFFERING_DB_NAME" -c "REVOKE CONNECT ON DATABASE \"${OFFERING_DB_NAME}\" FROM PUBLIC" || return 1; fi
}

# pg_isready can succeed while the image entrypoint is still creating the
# configured database. Retry the actual role/database/extension work so a
# transient first-start race does not fail the Postgres container hook.
until bootstrap_geodata; do
  sleep 2
done
