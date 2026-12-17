# CONVERO

B2B Server-Side Attribution Analytics, Conversions API Infrastructure & Revenue Telemetry SaaS.

This repository holds the genesis bootstrap plus Sprint 1 webhook ingest, the Meta data deletion callback, and a Marketing API accumulator that stays off unless `META_ACCUMULATOR_ENABLED=true`. It does not contain product screens. Sprint 2 waits for review.

`convero.example` is a provisional hostname, not a production domain.

The constitution is `AGENTS.md` and `.antigravity/rules.md`. Read both before changing the tree.

## Layout

| Path | Role |
| --- | --- |
| `contracts/` | Protobuf v3, ConnectRPC generation, OpenAPI 3.1, Meta v27.0 validator |
| `services/core-ingest` | Rust ingest skeleton |
| `services/core-platform` | Go and Temporal package boundaries |
| `services/ai-revenue-engine` | Isolated Python FastAPI skeleton |
| `apps/edge-bridge` | Cloudflare Worker skeleton |
| `apps/web-app` | Next.js skeleton, health route only |
| `db/` | Postgres 18.7 and ClickHouse migrations |
| `infra/` | OpenTofu cells, Iceberg spec, Redpanda topics, OTel collector |
| `evals/golden_harness` | Invariant fixture gate |
| `tests/load` | k6 plan for local health checks |

## Local data plane

```bash
make up
make migrate
make down
```

`make up` starts Postgres 18.7, Valkey 9.2.2, Redpanda and Console, ClickHouse, Temporal and its UI, and the OpenTelemetry Collector. Images publish `linux/amd64` and `linux/arm64`. Compose does not force an emulated architecture.

The local database password is the placeholder `local-dev-only`.

## Checks

```bash
make lint
make test
make license-check
make proto
```

Monetization notes live in `docs/monetization.md`. Architecture and ADRs live in `docs/`.
