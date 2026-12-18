-- Append-only. 0001, 0002, and 0003 stay frozen.
-- A Graph call reserves a ledger row first. DLQ is a terminal disposition.

ALTER TABLE capi_idempotency_ledger DROP CONSTRAINT IF EXISTS capi_ledger_disposition;
ALTER TABLE capi_idempotency_ledger ADD CONSTRAINT capi_ledger_disposition CHECK (
  disposition IN ('accepted', 'rejected_stale', 'duplicate', 'dropped_stale', 'reserved', 'dlq')
);

ALTER TABLE data_deletion_requests DROP CONSTRAINT IF EXISTS data_deletion_requests_pkey;
ALTER TABLE data_deletion_requests ADD PRIMARY KEY (confirmation_code, workspace_id);

CREATE OR REPLACE FUNCTION app.workspace_for_phone(phone text)
RETURNS TABLE(workspace_id uuid, region_id region_id)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
  SELECT m.workspace_id, m.region_id
    FROM public.meta_connections AS m
   WHERE m.phone_number_id = phone
   LIMIT 1;
$$;

REVOKE ALL ON FUNCTION app.workspace_for_phone(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION app.workspace_for_phone(text) TO convero_app;

CREATE OR REPLACE FUNCTION app.paying_account_count()
RETURNS integer
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
  SELECT count(*)::integer
    FROM public.paddle_subscriptions
   WHERE status = 'active';
$$;

REVOKE ALL ON FUNCTION app.paying_account_count() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION app.paying_account_count() TO convero_app;

CREATE OR REPLACE FUNCTION app.deletion_status(code text)
RETURNS text
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
  SELECT status
    FROM public.data_deletion_requests
   WHERE confirmation_code = code
   ORDER BY created_at
   LIMIT 1;
$$;

REVOKE ALL ON FUNCTION app.deletion_status(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION app.deletion_status(text) TO convero_app;

CREATE UNIQUE INDEX IF NOT EXISTS meta_connections_phone_key ON meta_connections (phone_number_id);
