-- Seats, invites, agency grants, and the operator break-glass record.
-- Quota is not written here. A signed Paddle webhook remains the only writer.

CREATE TABLE IF NOT EXISTS workspace_members (
  workspace_id uuid NOT NULL REFERENCES workspaces (id),
  region_id region_id NOT NULL,
  subject text NOT NULL,
  email text NOT NULL,
  seat text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (workspace_id, subject),
  CONSTRAINT workspace_member_seat CHECK (seat IN ('owner', 'admin', 'member'))
);

CREATE TABLE IF NOT EXISTS workspace_invites (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  workspace_id uuid NOT NULL REFERENCES workspaces (id),
  region_id region_id NOT NULL,
  email text NOT NULL,
  seat text NOT NULL,
  token_hash text NOT NULL UNIQUE,
  status text NOT NULL DEFAULT 'pending',
  invited_by text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT workspace_invite_seat CHECK (seat IN ('owner', 'admin', 'member')),
  CONSTRAINT workspace_invite_status CHECK (status IN ('pending', 'accepted', 'revoked'))
);

CREATE TABLE IF NOT EXISTS agency_grants (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  agency_workspace_id uuid NOT NULL REFERENCES workspaces (id),
  client_workspace_id uuid NOT NULL REFERENCES workspaces (id),
  region_id region_id NOT NULL,
  subject text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (client_workspace_id, subject)
);

CREATE TABLE IF NOT EXISTS break_glass (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  workspace_id uuid NOT NULL REFERENCES workspaces (id),
  region_id region_id NOT NULL,
  actor text NOT NULL,
  reason text NOT NULL,
  until_at timestamptz NOT NULL,
  recorded_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT break_glass_reason CHECK (length(btrim(reason)) > 0)
);

CREATE OR REPLACE FUNCTION app.reject_last_owner_loss()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
  remaining integer;
BEGIN
  IF TG_OP = 'UPDATE' AND NEW.seat IS NOT DISTINCT FROM OLD.seat THEN
    RETURN NEW;
  END IF;
  IF OLD.seat = 'owner' AND (TG_OP = 'DELETE' OR NEW.seat IS DISTINCT FROM 'owner') THEN
    SELECT count(*) INTO remaining
      FROM workspace_members
     WHERE workspace_id = OLD.workspace_id
       AND seat = 'owner'
       AND subject <> OLD.subject;
    IF remaining < 1 THEN
      RAISE EXCEPTION 'last owner cannot be removed';
    END IF;
  END IF;
  IF TG_OP = 'DELETE' THEN
    RETURN OLD;
  END IF;
  RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS workspace_members_last_owner ON workspace_members;
CREATE TRIGGER workspace_members_last_owner
  BEFORE DELETE OR UPDATE ON workspace_members
  FOR EACH ROW EXECUTE FUNCTION app.reject_last_owner_loss();

CREATE OR REPLACE FUNCTION app.enforce_client_region()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
  parent_region region_id;
BEGIN
  SELECT w.region_id INTO parent_region
    FROM workspaces AS w
   WHERE w.id = NEW.client_workspace_id;
  IF parent_region IS NULL THEN
    RAISE EXCEPTION 'workspace % is not in this cell', NEW.client_workspace_id;
  END IF;
  IF NEW.region_id IS DISTINCT FROM parent_region THEN
    RAISE EXCEPTION 'region_id % does not match workspace region %', NEW.region_id, parent_region;
  END IF;
  RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS workspace_members_region ON workspace_members;
CREATE TRIGGER workspace_members_region
  BEFORE INSERT OR UPDATE ON workspace_members
  FOR EACH ROW EXECUTE FUNCTION app.enforce_workspace_region();

DROP TRIGGER IF EXISTS workspace_invites_region ON workspace_invites;
CREATE TRIGGER workspace_invites_region
  BEFORE INSERT OR UPDATE ON workspace_invites
  FOR EACH ROW EXECUTE FUNCTION app.enforce_workspace_region();

DROP TRIGGER IF EXISTS agency_grants_region ON agency_grants;
CREATE TRIGGER agency_grants_region
  BEFORE INSERT OR UPDATE ON agency_grants
  FOR EACH ROW EXECUTE FUNCTION app.enforce_client_region();

DROP TRIGGER IF EXISTS break_glass_region ON break_glass;
CREATE TRIGGER break_glass_region
  BEFORE INSERT OR UPDATE ON break_glass
  FOR EACH ROW EXECUTE FUNCTION app.enforce_workspace_region();

ALTER TABLE workspace_members ENABLE ROW LEVEL SECURITY;
ALTER TABLE workspace_members FORCE ROW LEVEL SECURITY;
ALTER TABLE workspace_invites ENABLE ROW LEVEL SECURITY;
ALTER TABLE workspace_invites FORCE ROW LEVEL SECURITY;
ALTER TABLE agency_grants ENABLE ROW LEVEL SECURITY;
ALTER TABLE agency_grants FORCE ROW LEVEL SECURITY;
ALTER TABLE break_glass ENABLE ROW LEVEL SECURITY;
ALTER TABLE break_glass FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS workspace_members_tenant ON workspace_members;
CREATE POLICY workspace_members_tenant ON workspace_members
  USING (workspace_id = current_setting('app.workspace_id', false)::uuid)
  WITH CHECK (workspace_id = current_setting('app.workspace_id', false)::uuid);

DROP POLICY IF EXISTS workspace_invites_tenant ON workspace_invites;
CREATE POLICY workspace_invites_tenant ON workspace_invites
  USING (workspace_id = current_setting('app.workspace_id', false)::uuid)
  WITH CHECK (workspace_id = current_setting('app.workspace_id', false)::uuid);

DROP POLICY IF EXISTS agency_grants_tenant ON agency_grants;
CREATE POLICY agency_grants_tenant ON agency_grants
  USING (
    agency_workspace_id = current_setting('app.workspace_id', false)::uuid
    OR client_workspace_id = current_setting('app.workspace_id', false)::uuid
  )
  WITH CHECK (
    agency_workspace_id = current_setting('app.workspace_id', false)::uuid
    OR client_workspace_id = current_setting('app.workspace_id', false)::uuid
  );

DROP POLICY IF EXISTS break_glass_tenant ON break_glass;
CREATE POLICY break_glass_tenant ON break_glass
  USING (workspace_id = current_setting('app.workspace_id', false)::uuid)
  WITH CHECK (workspace_id = current_setting('app.workspace_id', false)::uuid);

GRANT SELECT, INSERT, UPDATE, DELETE ON workspace_members, workspace_invites, agency_grants, break_glass TO convero_app;

CREATE OR REPLACE FUNCTION app.operator_workspace(target uuid)
RETURNS TABLE(
  workspace_id uuid,
  display_name text,
  region_id region_id,
  tier_cents integer,
  number_status text,
  deletion_status text
)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
  SELECT w.id,
         w.display_name,
         w.region_id,
         COALESCE((
           SELECT p.tier_cents
             FROM public.paddle_subscriptions AS p
            WHERE p.workspace_id = w.id AND p.status = 'active'
            ORDER BY p.tier_cents DESC
            LIMIT 1
         ), 0),
         CASE
           WHEN EXISTS (SELECT 1 FROM public.meta_connections AS m WHERE m.workspace_id = w.id)
             THEN 'connected'
           ELSE 'absent'
         END,
         COALESCE((
           SELECT d.status
             FROM public.data_deletion_requests AS d
            WHERE d.workspace_id = w.id
            ORDER BY d.created_at DESC
            LIMIT 1
         ), 'none')
    FROM public.workspaces AS w
   WHERE w.id = target;
$$;

REVOKE ALL ON FUNCTION app.operator_workspace(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION app.operator_workspace(uuid) TO convero_app;
