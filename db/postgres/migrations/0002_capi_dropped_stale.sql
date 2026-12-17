-- Append-only. 0001_init_schema.sql is frozen.
-- A Purchase older than 7 days is dropped_stale with its original event_time.

ALTER TABLE capi_idempotency_ledger DROP CONSTRAINT IF EXISTS capi_ledger_disposition;
ALTER TABLE capi_idempotency_ledger ADD CONSTRAINT capi_ledger_disposition CHECK (
  disposition IN ('accepted', 'rejected_stale', 'duplicate', 'dropped_stale')
);
