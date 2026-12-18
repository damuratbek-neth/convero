-- Subject membership for invite-only sign-in.
-- The login does not know a workspace yet, so the lookup is SECURITY DEFINER.
-- It returns seat and region only. Email stays in the table.

CREATE OR REPLACE FUNCTION app.membership_for_subject(target text)
RETURNS TABLE(workspace_id uuid, region_id region_id, seat text)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
  SELECT m.workspace_id, m.region_id, m.seat
    FROM public.workspace_members AS m
   WHERE m.subject = target;
$$;

REVOKE ALL ON FUNCTION app.membership_for_subject(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION app.membership_for_subject(text) TO convero_app;
