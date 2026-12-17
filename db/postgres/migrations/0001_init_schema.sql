-- CONVERO cell schema. region_id is us-east, eu-central, or me-central.
-- Row level security keys off the session GUC app.workspace_id.
-- The local superuser bypasses row level security. Production uses convero_app.

CREATE SCHEMA IF NOT EXISTS app;

DO $$
BEGIN
  CREATE ROLE convero_app NOLOGIN;
EXCEPTION
  WHEN duplicate_object THEN NULL;
END
$$;

ALTER ROLE convero_app NOSUPERUSER NOBYPASSRLS NOINHERIT;

DO $$
BEGIN
  CREATE TYPE region_id AS ENUM ('us-east', 'eu-central', 'me-central');
EXCEPTION
  WHEN duplicate_object THEN NULL;
END
$$;

CREATE OR REPLACE FUNCTION app.enforce_workspace_region()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
  parent_region region_id;
BEGIN
  SELECT w.region_id
    INTO parent_region
    FROM workspaces AS w
   WHERE w.id = NEW.workspace_id;
  IF parent_region IS NULL THEN
    RAISE EXCEPTION 'workspace % is not in this cell', NEW.workspace_id;
  END IF;
  IF NEW.region_id IS DISTINCT FROM parent_region THEN
    RAISE EXCEPTION 'region_id % does not match workspace region %', NEW.region_id, parent_region;
  END IF;
  RETURN NEW;
END;
$$;

CREATE OR REPLACE FUNCTION app.reject_audit_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  RAISE EXCEPTION 'audit_logs is append-only';
END;
$$;

CREATE TABLE IF NOT EXISTS workspaces (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  region_id region_id NOT NULL,
  display_name text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT workspaces_display_name_present CHECK (length(btrim(display_name)) > 0)
);

CREATE TABLE IF NOT EXISTS meta_connections (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  workspace_id uuid NOT NULL REFERENCES workspaces (id),
  region_id region_id NOT NULL,
  waba_id text NOT NULL,
  phone_number_id text NOT NULL,
  page_id text,
  whatsapp_business_account_id text,
  is_on_biz_app boolean,
  platform_type text,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT meta_connections_platform_type CHECK (
    platform_type IS NULL OR platform_type IN ('CLOUD_API')
  )
);

CREATE TABLE IF NOT EXISTS ad_snapshots (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  workspace_id uuid NOT NULL REFERENCES workspaces (id),
  region_id region_id NOT NULL,
  ad_account_id text NOT NULL,
  snapshot_date date NOT NULL,
  ad_id text,
  adset_id text,
  campaign_id text,
  creative_thumbnail text,
  object_key text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT ad_snapshots_object_prefix CHECK (object_key LIKE (region_id::text || '/%'))
);

CREATE TABLE IF NOT EXISTS identity_graph (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  workspace_id uuid NOT NULL REFERENCES workspaces (id),
  region_id region_id NOT NULL,
  gclid text,
  gbraid text,
  wbraid text,
  ttclid text,
  ctwa_clid text,
  fbp text,
  fbc text,
  client_ip_address text,
  client_user_agent text,
  ig_sid text,
  page_scoped_user_id text,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS pii_vault (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  workspace_id uuid NOT NULL REFERENCES workspaces (id),
  region_id region_id NOT NULL,
  kms_key_id text NOT NULL,
  dek_wrapped bytea NOT NULL,
  ciphertext bytea NOT NULL,
  algorithm text NOT NULL DEFAULT 'AES-256-GCM',
  object_key text NOT NULL,
  sha256_hex text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT pii_vault_algorithm CHECK (algorithm = 'AES-256-GCM'),
  CONSTRAINT pii_vault_sha256 CHECK (sha256_hex ~ '^[0-9a-f]{64}$'),
  CONSTRAINT pii_vault_object_prefix CHECK (object_key LIKE (region_id::text || '/%'))
);

ALTER TABLE pii_vault ADD COLUMN IF NOT EXISTS ciphertext bytea NOT NULL DEFAULT '\x'::bytea;
ALTER TABLE pii_vault ALTER COLUMN ciphertext DROP DEFAULT;

CREATE TABLE IF NOT EXISTS conversations (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  workspace_id uuid NOT NULL REFERENCES workspaces (id),
  region_id region_id NOT NULL,
  phone_number_id text NOT NULL,
  waba_id text NOT NULL,
  body_vault_id uuid REFERENCES pii_vault (id),
  started_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS revenue_events (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  workspace_id uuid NOT NULL REFERENCES workspaces (id),
  region_id region_id NOT NULL,
  amount_minor bigint NOT NULL,
  currency char(3) NOT NULL,
  confidence numeric(4, 3),
  source text NOT NULL,
  occurred_at timestamptz NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT revenue_events_amount CHECK (amount_minor >= 0),
  CONSTRAINT revenue_events_currency CHECK (currency ~ '^[A-Z]{3}$'),
  CONSTRAINT revenue_events_confidence CHECK (
    confidence IS NULL OR (confidence >= 0 AND confidence <= 1)
  )
);

CREATE TABLE IF NOT EXISTS capi_idempotency_ledger (
  workspace_id uuid NOT NULL REFERENCES workspaces (id),
  region_id region_id NOT NULL,
  dataset_id text NOT NULL,
  event_id text NOT NULL,
  channel text NOT NULL,
  phone_number_id text,
  disposition text NOT NULL,
  event_time timestamptz NOT NULL,
  received_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (workspace_id, channel, dataset_id, event_id),
  CONSTRAINT capi_ledger_channel CHECK (channel IN ('web', 'messaging')),
  CONSTRAINT capi_ledger_disposition CHECK (
    disposition IN ('accepted', 'rejected_stale', 'duplicate')
  )
);

CREATE TABLE IF NOT EXISTS paddle_subscriptions (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  workspace_id uuid NOT NULL REFERENCES workspaces (id),
  region_id region_id NOT NULL,
  provider text NOT NULL DEFAULT 'paddle',
  tier_cents integer NOT NULL,
  currency char(3) NOT NULL DEFAULT 'USD',
  meta_fee_markup_bps integer NOT NULL DEFAULT 0,
  status text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT paddle_provider CHECK (provider = 'paddle'),
  CONSTRAINT paddle_tier CHECK (tier_cents IN (4900, 12900, 24900, 34900, 69900)),
  CONSTRAINT paddle_currency CHECK (currency = 'USD'),
  CONSTRAINT paddle_markup CHECK (meta_fee_markup_bps = 0),
  CONSTRAINT paddle_status CHECK (status IN ('active', 'past_due', 'canceled'))
);

CREATE TABLE IF NOT EXISTS audit_logs (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  workspace_id uuid NOT NULL REFERENCES workspaces (id),
  region_id region_id NOT NULL,
  actor text NOT NULL,
  action text NOT NULL,
  object_key text,
  recorded_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS data_deletion_requests (
  confirmation_code text PRIMARY KEY,
  workspace_id uuid NOT NULL REFERENCES workspaces (id),
  region_id region_id NOT NULL,
  user_id text NOT NULL,
  status text NOT NULL,
  shred_dek boolean NOT NULL,
  purge_vault boolean NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT data_deletion_status CHECK (status IN ('queued', 'shredded'))
);

CREATE INDEX IF NOT EXISTS meta_connections_workspace_idx
  ON meta_connections (workspace_id, region_id);
CREATE INDEX IF NOT EXISTS ad_snapshots_workspace_idx
  ON ad_snapshots (workspace_id, region_id, snapshot_date);
CREATE INDEX IF NOT EXISTS identity_graph_workspace_idx
  ON identity_graph (workspace_id, region_id);
CREATE INDEX IF NOT EXISTS identity_graph_gclid_idx
  ON identity_graph (workspace_id, gclid);
CREATE INDEX IF NOT EXISTS pii_vault_workspace_idx
  ON pii_vault (workspace_id, region_id);
CREATE INDEX IF NOT EXISTS conversations_phone_idx
  ON conversations (workspace_id, phone_number_id);
CREATE INDEX IF NOT EXISTS revenue_events_workspace_idx
  ON revenue_events (workspace_id, region_id, occurred_at);
CREATE INDEX IF NOT EXISTS audit_logs_workspace_idx
  ON audit_logs (workspace_id, recorded_at);
CREATE UNIQUE INDEX IF NOT EXISTS ad_snapshots_first_referral_idx
  ON ad_snapshots (workspace_id, ad_id)
  WHERE ad_id IS NOT NULL;

DROP TRIGGER IF EXISTS meta_connections_region ON meta_connections;
CREATE TRIGGER meta_connections_region
  BEFORE INSERT OR UPDATE ON meta_connections
  FOR EACH ROW EXECUTE FUNCTION app.enforce_workspace_region();

DROP TRIGGER IF EXISTS ad_snapshots_region ON ad_snapshots;
CREATE TRIGGER ad_snapshots_region
  BEFORE INSERT OR UPDATE ON ad_snapshots
  FOR EACH ROW EXECUTE FUNCTION app.enforce_workspace_region();

DROP TRIGGER IF EXISTS identity_graph_region ON identity_graph;
CREATE TRIGGER identity_graph_region
  BEFORE INSERT OR UPDATE ON identity_graph
  FOR EACH ROW EXECUTE FUNCTION app.enforce_workspace_region();

DROP TRIGGER IF EXISTS pii_vault_region ON pii_vault;
CREATE TRIGGER pii_vault_region
  BEFORE INSERT OR UPDATE ON pii_vault
  FOR EACH ROW EXECUTE FUNCTION app.enforce_workspace_region();

DROP TRIGGER IF EXISTS conversations_region ON conversations;
CREATE TRIGGER conversations_region
  BEFORE INSERT OR UPDATE ON conversations
  FOR EACH ROW EXECUTE FUNCTION app.enforce_workspace_region();

DROP TRIGGER IF EXISTS revenue_events_region ON revenue_events;
CREATE TRIGGER revenue_events_region
  BEFORE INSERT OR UPDATE ON revenue_events
  FOR EACH ROW EXECUTE FUNCTION app.enforce_workspace_region();

DROP TRIGGER IF EXISTS capi_idempotency_ledger_region ON capi_idempotency_ledger;
CREATE TRIGGER capi_idempotency_ledger_region
  BEFORE INSERT OR UPDATE ON capi_idempotency_ledger
  FOR EACH ROW EXECUTE FUNCTION app.enforce_workspace_region();

DROP TRIGGER IF EXISTS paddle_subscriptions_region ON paddle_subscriptions;
CREATE TRIGGER paddle_subscriptions_region
  BEFORE INSERT OR UPDATE ON paddle_subscriptions
  FOR EACH ROW EXECUTE FUNCTION app.enforce_workspace_region();

DROP TRIGGER IF EXISTS data_deletion_requests_region ON data_deletion_requests;
CREATE TRIGGER data_deletion_requests_region
  BEFORE INSERT OR UPDATE ON data_deletion_requests
  FOR EACH ROW EXECUTE FUNCTION app.enforce_workspace_region();

DROP TRIGGER IF EXISTS audit_logs_region ON audit_logs;
CREATE TRIGGER audit_logs_region
  BEFORE INSERT OR UPDATE ON audit_logs
  FOR EACH ROW EXECUTE FUNCTION app.enforce_workspace_region();

DROP TRIGGER IF EXISTS audit_logs_append_only ON audit_logs;
CREATE TRIGGER audit_logs_append_only
  BEFORE UPDATE OR DELETE ON audit_logs
  FOR EACH ROW EXECUTE FUNCTION app.reject_audit_mutation();

ALTER TABLE workspaces ENABLE ROW LEVEL SECURITY;
ALTER TABLE workspaces FORCE ROW LEVEL SECURITY;
ALTER TABLE meta_connections ENABLE ROW LEVEL SECURITY;
ALTER TABLE meta_connections FORCE ROW LEVEL SECURITY;
ALTER TABLE ad_snapshots ENABLE ROW LEVEL SECURITY;
ALTER TABLE ad_snapshots FORCE ROW LEVEL SECURITY;
ALTER TABLE identity_graph ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity_graph FORCE ROW LEVEL SECURITY;
ALTER TABLE pii_vault ENABLE ROW LEVEL SECURITY;
ALTER TABLE pii_vault FORCE ROW LEVEL SECURITY;
ALTER TABLE conversations ENABLE ROW LEVEL SECURITY;
ALTER TABLE conversations FORCE ROW LEVEL SECURITY;
ALTER TABLE revenue_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE revenue_events FORCE ROW LEVEL SECURITY;
ALTER TABLE capi_idempotency_ledger ENABLE ROW LEVEL SECURITY;
ALTER TABLE capi_idempotency_ledger FORCE ROW LEVEL SECURITY;
ALTER TABLE paddle_subscriptions ENABLE ROW LEVEL SECURITY;
ALTER TABLE paddle_subscriptions FORCE ROW LEVEL SECURITY;
ALTER TABLE audit_logs ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit_logs FORCE ROW LEVEL SECURITY;
ALTER TABLE data_deletion_requests ENABLE ROW LEVEL SECURITY;
ALTER TABLE data_deletion_requests FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS workspaces_tenant ON workspaces;
CREATE POLICY workspaces_tenant ON workspaces
  USING (id = current_setting('app.workspace_id', false)::uuid)
  WITH CHECK (id = current_setting('app.workspace_id', false)::uuid);

DROP POLICY IF EXISTS meta_connections_tenant ON meta_connections;
CREATE POLICY meta_connections_tenant ON meta_connections
  USING (workspace_id = current_setting('app.workspace_id', false)::uuid)
  WITH CHECK (workspace_id = current_setting('app.workspace_id', false)::uuid);

DROP POLICY IF EXISTS ad_snapshots_tenant ON ad_snapshots;
CREATE POLICY ad_snapshots_tenant ON ad_snapshots
  USING (workspace_id = current_setting('app.workspace_id', false)::uuid)
  WITH CHECK (workspace_id = current_setting('app.workspace_id', false)::uuid);

DROP POLICY IF EXISTS identity_graph_tenant ON identity_graph;
CREATE POLICY identity_graph_tenant ON identity_graph
  USING (workspace_id = current_setting('app.workspace_id', false)::uuid)
  WITH CHECK (workspace_id = current_setting('app.workspace_id', false)::uuid);

DROP POLICY IF EXISTS pii_vault_tenant ON pii_vault;
CREATE POLICY pii_vault_tenant ON pii_vault
  USING (workspace_id = current_setting('app.workspace_id', false)::uuid)
  WITH CHECK (workspace_id = current_setting('app.workspace_id', false)::uuid);

DROP POLICY IF EXISTS conversations_tenant ON conversations;
CREATE POLICY conversations_tenant ON conversations
  USING (workspace_id = current_setting('app.workspace_id', false)::uuid)
  WITH CHECK (workspace_id = current_setting('app.workspace_id', false)::uuid);

DROP POLICY IF EXISTS revenue_events_tenant ON revenue_events;
CREATE POLICY revenue_events_tenant ON revenue_events
  USING (workspace_id = current_setting('app.workspace_id', false)::uuid)
  WITH CHECK (workspace_id = current_setting('app.workspace_id', false)::uuid);

DROP POLICY IF EXISTS capi_idempotency_ledger_tenant ON capi_idempotency_ledger;
CREATE POLICY capi_idempotency_ledger_tenant ON capi_idempotency_ledger
  USING (workspace_id = current_setting('app.workspace_id', false)::uuid)
  WITH CHECK (workspace_id = current_setting('app.workspace_id', false)::uuid);

DROP POLICY IF EXISTS paddle_subscriptions_tenant ON paddle_subscriptions;
CREATE POLICY paddle_subscriptions_tenant ON paddle_subscriptions
  USING (workspace_id = current_setting('app.workspace_id', false)::uuid)
  WITH CHECK (workspace_id = current_setting('app.workspace_id', false)::uuid);

DROP POLICY IF EXISTS audit_logs_tenant ON audit_logs;
CREATE POLICY audit_logs_tenant ON audit_logs
  USING (workspace_id = current_setting('app.workspace_id', false)::uuid)
  WITH CHECK (workspace_id = current_setting('app.workspace_id', false)::uuid);

DROP POLICY IF EXISTS data_deletion_requests_tenant ON data_deletion_requests;
CREATE POLICY data_deletion_requests_tenant ON data_deletion_requests
  USING (workspace_id = current_setting('app.workspace_id', false)::uuid)
  WITH CHECK (workspace_id = current_setting('app.workspace_id', false)::uuid);

GRANT USAGE ON SCHEMA public, app TO convero_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO convero_app;
REVOKE UPDATE, DELETE ON audit_logs FROM convero_app;
GRANT INSERT, SELECT ON audit_logs TO convero_app;

COMMENT ON TABLE pii_vault IS
  'Per-tenant envelope. ciphertext is AES-256-GCM under dek_wrapped. Plaintext is not stored. object_key starts with region_id/.';
COMMENT ON TABLE identity_graph IS
  'gclid, gbraid, wbraid, and ttclid are stored raw. Never SHA-256 ctwa_clid, fbp, fbc, client_ip_address, client_user_agent, ig_sid, or page_scoped_user_id.';
COMMENT ON TABLE capi_idempotency_ledger IS
  'Messaging CAPI ledger. Web CAPI dedup is the 48h Valkey key. Reject messaging events older than 7 days in the dispatcher.';
COMMENT ON TABLE paddle_subscriptions IS
  'Fiat USD tiers 4900, 12900, 24900, 34900, and 69900 cents. Meta fee markup is fixed at 0.';
