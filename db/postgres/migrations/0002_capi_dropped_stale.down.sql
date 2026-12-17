DELETE FROM capi_idempotency_ledger WHERE disposition = 'dropped_stale';

ALTER TABLE capi_idempotency_ledger DROP CONSTRAINT IF EXISTS capi_ledger_disposition;
ALTER TABLE capi_idempotency_ledger ADD CONSTRAINT capi_ledger_disposition CHECK (
  disposition IN ('accepted', 'rejected_stale', 'duplicate')
);
