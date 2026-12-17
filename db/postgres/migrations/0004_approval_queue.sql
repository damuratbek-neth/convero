CREATE TABLE IF NOT EXISTS approval_queue (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  workspace_id uuid NOT NULL REFERENCES workspaces (id),
  region_id region_id NOT NULL,
  workflow_id text NOT NULL UNIQUE,
  event_id text NOT NULL,
  confidence numeric NOT NULL,
  status text NOT NULL DEFAULT 'pending',
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT approval_status CHECK (status IN ('pending', 'approved', 'rejected'))
);

DROP TRIGGER IF EXISTS approval_queue_region ON approval_queue;
CREATE TRIGGER approval_queue_region
  BEFORE INSERT OR UPDATE ON approval_queue
  FOR EACH ROW EXECUTE FUNCTION app.enforce_workspace_region();

ALTER TABLE approval_queue ENABLE ROW LEVEL SECURITY;
ALTER TABLE approval_queue FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS approval_queue_tenant ON approval_queue;
CREATE POLICY approval_queue_tenant ON approval_queue
  USING (workspace_id = current_setting('app.workspace_id', false)::uuid)
  WITH CHECK (workspace_id = current_setting('app.workspace_id', false)::uuid);

GRANT SELECT, INSERT, UPDATE, DELETE ON approval_queue TO convero_app;
