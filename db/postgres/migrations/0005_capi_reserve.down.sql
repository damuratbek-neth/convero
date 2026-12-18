DROP INDEX IF EXISTS meta_connections_phone_key;
DROP FUNCTION IF EXISTS app.deletion_status(text);
DROP FUNCTION IF EXISTS app.paying_account_count();
DROP FUNCTION IF EXISTS app.workspace_for_phone(text);

ALTER TABLE data_deletion_requests DROP CONSTRAINT IF EXISTS data_deletion_requests_pkey;
ALTER TABLE data_deletion_requests ADD PRIMARY KEY (confirmation_code);

DELETE FROM capi_idempotency_ledger WHERE disposition IN ('reserved', 'dlq');
ALTER TABLE capi_idempotency_ledger DROP CONSTRAINT IF EXISTS capi_ledger_disposition;
ALTER TABLE capi_idempotency_ledger ADD CONSTRAINT capi_ledger_disposition CHECK (
  disposition IN ('accepted', 'rejected_stale', 'duplicate', 'dropped_stale')
);
