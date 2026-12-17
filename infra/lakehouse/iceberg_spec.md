# Iceberg sink

Status: optional. Genesis does not create a catalog, a bucket, or a writer.

The sink, when enabled, keeps one table family per analytical subject (`ad_spend_hourly`, `messaging_events`, `attributed_revenue`, `sales_leakage_metrics`, `live_dollar_traces`). Every table uses the same partition spec so a compaction job cannot mix cells.

## Partition spec

| Field | Source column | Transform |
| --- | --- | --- |
| `region_id` | `region_id` | identity |
| `event_date` | `occurred_at` | day |
| `workspace_bucket` | `workspace_id` | bucket[64] |

`region_id` is `us-east`, `eu-central`, or `me-central`. `workspace_bucket` is a 64-bucket hash of `workspace_id`, not the raw id, so the sink stays bounded as tenants grow.

## Object layout

```text
s3://convero-example-lake/{region_id}/event_date=YYYY-MM-DD/workspace_bucket=N/data/
```

`convero.example` in the bucket name is provisional. The prefix always starts with the cell `region_id`.

## Rules

- Write the sink from ClickHouse exports inside the same cell. Do not replicate plaintext PII into the lake.
- Message bodies stay in the cell object vault. Analytics rows carry amounts, counts, and click-id kind.
- File format is Parquet. Spec version is Iceberg v2.
- A cell outage leaves the other cells' snapshots readable because partitions do not share a `region_id`.
