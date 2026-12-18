#!/bin/sh
set -eu
cd "$(dirname "$0")/.."

ADMIN="psql -v ON_ERROR_STOP=1 -h ${PGHOST:-127.0.0.1} -p ${PGPORT:-5432} -U ${PGUSER:-postgres} -d postgres"
CHECK_DB="${PGCHECK_DATABASE:-convero_plane_check}"
PSQL="psql -v ON_ERROR_STOP=1 -h ${PGHOST:-127.0.0.1} -p ${PGPORT:-5432} -U ${PGUSER:-postgres} -d ${CHECK_DB}"

$ADMIN -c "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '${CHECK_DB}' AND pid <> pg_backend_pid();" >/dev/null || true
$ADMIN -c "DROP DATABASE IF EXISTS ${CHECK_DB};"
$ADMIN -c "CREATE DATABASE ${CHECK_DB};"

$PSQL -f db/postgres/migrations/0001_init_schema.sql
$PSQL -f db/postgres/migrations/0002_capi_dropped_stale.sql
$PSQL -f db/postgres/migrations/0003_product_surface.sql
$PSQL -f db/postgres/migrations/0004_approval_queue.sql
$PSQL -f db/postgres/migrations/0005_capi_reserve.sql
$PSQL -f db/postgres/migrations/0006_seats_and_operator.sql
$PSQL -f db/postgres/migrations/0007_membership_lookup.sql
$PSQL <<'SQL'
DO $$
BEGIN
  IF EXISTS (
    SELECT 1 FROM pg_roles
    WHERE rolname = 'convero_app' AND (rolsuper OR rolbypassrls OR rolcanlogin)
  ) THEN
    RAISE EXCEPTION 'convero_app must be nosuperuser nobypassrls nologin';
  END IF;
END
$$;
DROP ROLE IF EXISTS rls_login;
CREATE ROLE rls_login LOGIN PASSWORD 'local-dev-only' NOSUPERUSER NOBYPASSRLS INHERIT;
GRANT convero_app TO rls_login;
SQL

PGPASSWORD=local-dev-only psql -v ON_ERROR_STOP=1 \
  -h "${PGHOST:-127.0.0.1}" -p "${PGPORT:-5432}" \
  -U rls_login -d "${CHECK_DB}" <<'SQL'
DO $$
DECLARE
  is_super boolean;
  bypass boolean;
BEGIN
  SELECT rolsuper, rolbypassrls INTO is_super, bypass
  FROM pg_roles WHERE rolname = current_user;
  IF current_user <> 'rls_login' OR is_super OR bypass THEN
    RAISE EXCEPTION 'expected restricted role, got %', current_user;
  END IF;
END
$$;

SELECT set_config('app.workspace_id', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', false);
INSERT INTO workspaces (id, region_id, display_name)
VALUES ('aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'us-east', 'A');
INSERT INTO identity_graph (workspace_id, region_id, gclid)
VALUES ('aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'us-east', 'gclid-a');

SELECT set_config('app.workspace_id', 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb', false);
INSERT INTO workspaces (id, region_id, display_name)
VALUES ('bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb', 'us-east', 'B');
INSERT INTO identity_graph (workspace_id, region_id, gclid)
VALUES ('bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb', 'us-east', 'gclid-b');

DO $$
DECLARE
  seen integer;
BEGIN
  SELECT count(*) INTO seen FROM identity_graph WHERE gclid = 'gclid-a';
  IF seen <> 0 THEN
    RAISE EXCEPTION 'cross-tenant read returned % rows', seen;
  END IF;
  SELECT count(*) INTO seen FROM identity_graph;
  IF seen <> 1 THEN
    RAISE EXCEPTION 'tenant B saw % identity rows', seen;
  END IF;
END
$$;

UPDATE identity_graph SET gclid = 'hijack' WHERE gclid = 'gclid-a';

DO $$
BEGIN
  INSERT INTO identity_graph (workspace_id, region_id, gclid)
  VALUES ('aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'us-east', 'nope');
  RAISE EXCEPTION 'cross-tenant insert was accepted';
EXCEPTION
  WHEN OTHERS THEN
    IF SQLERRM LIKE '%was accepted%' THEN
      RAISE;
    END IF;
END
$$;

DO $$
BEGIN
  INSERT INTO revenue_events (workspace_id, region_id, amount_minor, currency, source, occurred_at)
  VALUES ('bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb', 'eu-central', 100, 'USD', 'test', now());
  RAISE EXCEPTION 'cross-region insert was accepted';
EXCEPTION
  WHEN OTHERS THEN
    IF SQLERRM LIKE '%was accepted%' THEN
      RAISE;
    END IF;
    IF SQLERRM NOT LIKE '%does not match workspace region%' THEN
      RAISE EXCEPTION 'unexpected cross-region error: %', SQLERRM;
    END IF;
END
$$;

SELECT set_config('app.workspace_id', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', false);
INSERT INTO capi_idempotency_ledger (
  workspace_id, region_id, dataset_id, event_id, channel, disposition, event_time
) VALUES (
  'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'us-east', 'ds', 'old-buy', 'messaging', 'dropped_stale', '2020-01-01T00:00:00Z'
);

INSERT INTO workspace_members (workspace_id, region_id, subject, email, seat)
VALUES ('aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'us-east', 'owner-a', 'a@example.com', 'owner');

DO $$
BEGIN
  DELETE FROM workspace_members
   WHERE workspace_id = 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa' AND subject = 'owner-a';
  RAISE EXCEPTION 'last owner delete was accepted';
EXCEPTION
  WHEN OTHERS THEN
    IF SQLERRM LIKE '%was accepted%' THEN
      RAISE;
    END IF;
    IF SQLERRM NOT LIKE '%last owner cannot be removed%' THEN
      RAISE EXCEPTION 'unexpected owner error: %', SQLERRM;
    END IF;
END
$$;

SELECT set_config('app.workspace_id', 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb', false);
DO $$
DECLARE
  seen integer;
BEGIN
  PERFORM set_config('app.workspace_id', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', true);
  SELECT count(*) INTO seen FROM identity_graph WHERE gclid = 'gclid-a';
  IF seen <> 1 THEN
    RAISE EXCEPTION 'workspace A lost its row (%);', seen;
  END IF;
  SELECT count(*) INTO seen FROM identity_graph WHERE gclid = 'hijack';
  IF seen <> 0 THEN
    RAISE EXCEPTION 'cross-tenant update landed';
  END IF;
END
$$;
SQL

$PSQL <<'SQL'
REVOKE convero_app FROM rls_login;
DROP ROLE rls_login;
SQL
$PSQL -f db/postgres/migrations/0007_membership_lookup.down.sql
$PSQL -f db/postgres/migrations/0006_seats_and_operator.down.sql
$PSQL -f db/postgres/migrations/0005_capi_reserve.down.sql
$PSQL -f db/postgres/migrations/0004_approval_queue.down.sql
$PSQL -f db/postgres/migrations/0003_product_surface.down.sql
$PSQL -f db/postgres/migrations/0002_capi_dropped_stale.down.sql
$PSQL -f db/postgres/migrations/0001_init_schema.down.sql
$PSQL <<'SQL'
DO $$
BEGIN
  IF to_regclass('public.workspaces') IS NOT NULL THEN
    RAISE EXCEPTION 'down migration left workspaces';
  END IF;
END
$$;
SQL
$ADMIN -c "DROP DATABASE IF EXISTS ${CHECK_DB};"

if [ "${CELL_PLANE:-0}" = "1" ] && [ "${SKIP_CLICKHOUSE:-0}" = "1" ]; then
  echo "SKIP_CLICKHOUSE is not allowed on the cell path" >&2
  exit 1
fi
if [ "${SKIP_CLICKHOUSE:-0}" != "1" ]; then
  python3 - <<'PY'
import os
import time
import urllib.request

url = os.environ["CH_URL"].rstrip("/") + "/ping"
last = "no response"
for _ in range(60):
    try:
        with urllib.request.urlopen(url, timeout=2) as response:
            if b"Ok" in response.read():
                print("clickhouse ping ok")
                break
    except Exception as exc:
        last = exc
    time.sleep(2)
else:
    raise SystemExit(f"clickhouse ping failed: {last}")
PY
  python3 scripts/clickhouse_apply.py
fi

echo "data plane checks passed"
