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
for file in /sql/0001_init_schema.sql /sql/0002_capi_dropped_stale.sql /sql/0003_product_surface.sql /sql/0004_approval_queue.sql /sql/seed.sql; do
  psql -h postgres -U postgres -d convero -v ON_ERROR_STOP=1 -f "$file"
done
