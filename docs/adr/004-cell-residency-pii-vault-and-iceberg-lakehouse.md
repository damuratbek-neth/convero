# ADR 004: Cell residency, PII vault, and Iceberg lakehouse

Status: Accepted
Date: 2026-12-17

## Context

Tenant data for the United States, Europe, and the Middle East and North Africa must stay in-cell. A single global Postgres primary would put plaintext PII on the wrong side of a residency boundary. Analytics still needs a columnar store and, later, an optional lakehouse sink.

## Decision

Each cell is one `region_id`: `us-east`, `eu-central`, or `me-central`.

- Postgres stores operational rows. Every tenant table has `region_id`. A trigger rejects a child row whose region differs from its workspace. Row level security on `app.workspace_id` is forced. The runtime role `convero_app` is not a superuser and cannot bypass row level security. Local compose uses the Postgres superuser, which bypasses row level security. Production connections use `convero_app`.
- The PII vault table stores envelope metadata: KMS key id, wrapped data key, algorithm `AES-256-GCM`, SHA-256 of the plaintext, and an object key. The object key starts with `{region_id}/`. The table has no plaintext column.
- Valkey keys for idempotency live in the cell cache. The TTL is 48 hours.
- Kafka envelopes carry `region_id`. Redpanda topics are created per cell with the retention in `infra/redpanda/topics.json`.
- ClickHouse tables partition by `region_id` and month. They store aggregates and hashes, not message bodies.
- Apache Iceberg is an optional sink. The partition spec is `region_id` (identity), `event_date` (day), and `workspace_bucket` (bucket of `workspace_id`). See `infra/lakehouse/iceberg_spec.md`. Genesis does not create a catalog.
- OpenTofu state is encrypted with PBKDF2 and AES-GCM, and the remote backend has server-side encryption. Each cell has its own state key under `infra/opentofu/cells/`. No cloud resources are declared.

Object prefix shape: `{region_id}/{workspace_id}/...` for operational objects, and the Iceberg layout in the lakehouse spec for the sink.

## Consequences

- Cross-cell joins of the vault are forbidden.
- A workspace cannot move regions by an update. The region trigger and the workspace primary key make a move a new workspace.
- Iceberg remains optional. ClickHouse is the operational analytics store.
- Encrypting state means a lost passphrase makes the state unreadable. Passphrases are injected at plan time and are not committed.

## Alternatives considered

A shared multi-region Postgres with row filters was rejected. Filters are not a residency boundary once a backup leaves the cell. Hash-partitioning Iceberg by raw `workspace_id` was rejected because cardinality would create a partition per tenant. `workspace_bucket` keeps the spec bounded.
