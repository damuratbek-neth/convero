INSERT INTO workspaces (id, region_id, display_name)
VALUES ('11111111-1111-1111-1111-111111111111', 'us-east', 'North')
ON CONFLICT (id) DO NOTHING;
