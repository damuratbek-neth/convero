ALTER TABLE paddle_subscriptions ADD COLUMN IF NOT EXISTS provider_id text;
ALTER TABLE paddle_subscriptions ADD COLUMN IF NOT EXISTS workspace_quota integer NOT NULL DEFAULT 1;
ALTER TABLE paddle_subscriptions ADD COLUMN IF NOT EXISTS conversation_quota integer NOT NULL DEFAULT 0;

CREATE UNIQUE INDEX IF NOT EXISTS paddle_provider_id_key ON paddle_subscriptions (provider_id);

CREATE TABLE IF NOT EXISTS auth_sessions (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  workspace_id uuid NOT NULL REFERENCES workspaces (id),
  region_id region_id NOT NULL,
  subject text NOT NULL,
  provider text NOT NULL,
  passkey_ready boolean NOT NULL DEFAULT true,
  expires_at timestamptz NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT auth_provider CHECK (provider IN ('oidc', 'mock'))
);

CREATE TABLE IF NOT EXISTS paddle_webhook_events (
  event_id text PRIMARY KEY,
  workspace_id uuid NOT NULL REFERENCES workspaces (id),
  region_id region_id NOT NULL,
  event_type text NOT NULL,
  received_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT paddle_event_type CHECK (event_type IN (
    'subscription.created',
    'subscription.updated',
    'subscription.canceled',
    'subscription.past_due',
    'transaction.completed'
  ))
);

CREATE TABLE IF NOT EXISTS custom_domains (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  workspace_id uuid NOT NULL REFERENCES workspaces (id),
  region_id region_id NOT NULL,
  hostname text NOT NULL UNIQUE,
  cname_target text NOT NULL,
  saas_state text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT custom_domain_state CHECK (saas_state IN ('pending', 'active', 'moved', 'blocked'))
);

CREATE TABLE IF NOT EXISTS mcp_oauth_clients (
  client_id text PRIMARY KEY,
  workspace_id uuid NOT NULL REFERENCES workspaces (id),
  region_id region_id NOT NULL,
  token_hash text NOT NULL UNIQUE,
  scopes text NOT NULL,
  expires_at timestamptz NOT NULL,
  revoked_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT mcp_scopes CHECK (scopes = 'read')
);

DROP TRIGGER IF EXISTS auth_sessions_region ON auth_sessions;
CREATE TRIGGER auth_sessions_region
  BEFORE INSERT OR UPDATE ON auth_sessions
  FOR EACH ROW EXECUTE FUNCTION app.enforce_workspace_region();

DROP TRIGGER IF EXISTS paddle_webhook_events_region ON paddle_webhook_events;
CREATE TRIGGER paddle_webhook_events_region
  BEFORE INSERT OR UPDATE ON paddle_webhook_events
  FOR EACH ROW EXECUTE FUNCTION app.enforce_workspace_region();

DROP TRIGGER IF EXISTS custom_domains_region ON custom_domains;
CREATE TRIGGER custom_domains_region
  BEFORE INSERT OR UPDATE ON custom_domains
  FOR EACH ROW EXECUTE FUNCTION app.enforce_workspace_region();

DROP TRIGGER IF EXISTS mcp_oauth_clients_region ON mcp_oauth_clients;
CREATE TRIGGER mcp_oauth_clients_region
  BEFORE INSERT OR UPDATE ON mcp_oauth_clients
  FOR EACH ROW EXECUTE FUNCTION app.enforce_workspace_region();

ALTER TABLE auth_sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE auth_sessions FORCE ROW LEVEL SECURITY;
ALTER TABLE paddle_webhook_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE paddle_webhook_events FORCE ROW LEVEL SECURITY;
ALTER TABLE custom_domains ENABLE ROW LEVEL SECURITY;
ALTER TABLE custom_domains FORCE ROW LEVEL SECURITY;
ALTER TABLE mcp_oauth_clients ENABLE ROW LEVEL SECURITY;
ALTER TABLE mcp_oauth_clients FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS auth_sessions_tenant ON auth_sessions;
CREATE POLICY auth_sessions_tenant ON auth_sessions
  USING (workspace_id = current_setting('app.workspace_id', false)::uuid)
  WITH CHECK (workspace_id = current_setting('app.workspace_id', false)::uuid);

DROP POLICY IF EXISTS paddle_webhook_events_tenant ON paddle_webhook_events;
CREATE POLICY paddle_webhook_events_tenant ON paddle_webhook_events
  USING (workspace_id = current_setting('app.workspace_id', false)::uuid)
  WITH CHECK (workspace_id = current_setting('app.workspace_id', false)::uuid);

DROP POLICY IF EXISTS custom_domains_tenant ON custom_domains;
CREATE POLICY custom_domains_tenant ON custom_domains
  USING (workspace_id = current_setting('app.workspace_id', false)::uuid)
  WITH CHECK (workspace_id = current_setting('app.workspace_id', false)::uuid);

DROP POLICY IF EXISTS mcp_oauth_clients_tenant ON mcp_oauth_clients;
CREATE POLICY mcp_oauth_clients_tenant ON mcp_oauth_clients
  USING (workspace_id = current_setting('app.workspace_id', false)::uuid)
  WITH CHECK (workspace_id = current_setting('app.workspace_id', false)::uuid);

-- Lookup is by token hash before the caller knows the workspace. The function returns that one row.
-- Direct reads of mcp_oauth_clients stay on the workspace policy.
CREATE OR REPLACE FUNCTION app.mcp_workspace(token_hash text)
RETURNS TABLE (workspace_id uuid, region_id region_id)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = public
AS $$
  SELECT c.workspace_id, c.region_id
  FROM mcp_oauth_clients AS c
  WHERE c.token_hash = mcp_workspace.token_hash
    AND c.revoked_at IS NULL
    AND c.expires_at > now()
$$;

REVOKE ALL ON FUNCTION app.mcp_workspace(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION app.mcp_workspace(text) TO convero_app;

GRANT SELECT, INSERT, UPDATE, DELETE ON auth_sessions, paddle_webhook_events, custom_domains, mcp_oauth_clients TO convero_app;
