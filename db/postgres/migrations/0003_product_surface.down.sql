DROP FUNCTION IF EXISTS app.mcp_workspace(text);

DROP TABLE IF EXISTS mcp_oauth_clients;
DROP TABLE IF EXISTS custom_domains;
DROP TABLE IF EXISTS paddle_webhook_events;
DROP TABLE IF EXISTS auth_sessions;

DROP INDEX IF EXISTS paddle_provider_id_key;
ALTER TABLE paddle_subscriptions DROP COLUMN IF EXISTS conversation_quota;
ALTER TABLE paddle_subscriptions DROP COLUMN IF EXISTS workspace_quota;
ALTER TABLE paddle_subscriptions DROP COLUMN IF EXISTS provider_id;
