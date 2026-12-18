INSERT INTO workspaces (id, region_id, display_name)
VALUES ('11111111-1111-1111-1111-111111111111', 'us-east', 'North')
ON CONFLICT (id) DO NOTHING;

INSERT INTO meta_connections (workspace_id, region_id, waba_id, phone_number_id, platform_type, is_on_biz_app)
SELECT '11111111-1111-1111-1111-111111111111', 'us-east', 'waba-demo', '15550001111', 'CLOUD_API', true
WHERE NOT EXISTS (
  SELECT 1 FROM meta_connections WHERE phone_number_id = '15550001111'
);
