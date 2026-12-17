DROP TABLE IF EXISTS
  data_deletion_requests,
  audit_logs,
  paddle_subscriptions,
  capi_idempotency_ledger,
  revenue_events,
  conversations,
  pii_vault,
  identity_graph,
  ad_snapshots,
  meta_connections,
  workspaces
CASCADE;

DROP FUNCTION IF EXISTS app.reject_audit_mutation();
DROP FUNCTION IF EXISTS app.enforce_workspace_region();
DROP SCHEMA IF EXISTS app CASCADE;
DROP TYPE IF EXISTS region_id;

DO $$
BEGIN
  PERFORM 1 FROM pg_roles WHERE rolname = 'convero_app';
  IF FOUND THEN
    DROP OWNED BY convero_app;
    DROP ROLE convero_app;
  END IF;
END
$$;
