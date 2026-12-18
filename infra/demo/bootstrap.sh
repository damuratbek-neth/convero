#!/bin/sh
set -eu
export PGPASSWORD="${PGPASSWORD:-local-dev-only}"
psql -h postgres -U postgres -d postgres -v ON_ERROR_STOP=1 <<'SQL'
DO $$
BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'temporal') THEN
    CREATE ROLE temporal LOGIN PASSWORD 'local-dev-only';
  END IF;
END
$$;
SQL
psql -h postgres -U postgres -d postgres -v ON_ERROR_STOP=1 -c "SELECT 1 FROM pg_database WHERE datname = 'temporal'" | grep -q 1 \
  || psql -h postgres -U postgres -d postgres -v ON_ERROR_STOP=1 -c "CREATE DATABASE temporal OWNER temporal"
psql -h postgres -U postgres -d postgres -v ON_ERROR_STOP=1 <<'SQL'
DO $$
BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'convero_login') THEN
    CREATE ROLE convero_login LOGIN PASSWORD 'local-dev-only' NOSUPERUSER NOBYPASSRLS INHERIT;
  END IF;
END
$$;
SQL
for file in /sql/0001_init_schema.sql /sql/0002_capi_dropped_stale.sql /sql/0003_product_surface.sql /sql/0004_approval_queue.sql /sql/0005_capi_reserve.sql /sql/0006_seats_and_operator.sql /sql/0007_membership_lookup.sql /sql/seed.sql; do
  psql -h postgres -U postgres -d convero -v ON_ERROR_STOP=1 -f "$file"
done
psql -h postgres -U postgres -d convero -v ON_ERROR_STOP=1 <<'SQL'
GRANT convero_app TO convero_login;
GRANT USAGE ON SCHEMA public, app TO convero_login;
SQL
