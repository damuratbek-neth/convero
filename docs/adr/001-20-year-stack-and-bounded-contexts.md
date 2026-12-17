# ADR 001: 20-year stack and bounded contexts

Status: Accepted
Date: 2026-12-17

## Context

CONVERO needs one monorepo that can still be operated in twenty years: explicit contracts, a small license set, and replaceable infrastructure. The product is B2B Server-Side Attribution Analytics, Conversions API Infrastructure & Revenue Telemetry SaaS. Bulk messaging, WhatsApp broadcasts, cold outreach, and automatic direct messages are out of scope under the Paddle acceptable use policy from April 2026.

## Decision

Five bounded contexts share `contracts/` and nothing else.

1. `contracts` publishes Protobuf v3, ConnectRPC stubs for Go, Python, TypeScript, and Rust, gRPC stubs via Tonic, and an OpenAPI 3.1 document for the external HTTP surface.
2. `services/core-ingest` is Rust 1.100.1, edition 2024, on axum and tokio.
3. `services/core-platform` is Go 1.27.5 with the Temporal SDK. Package boundaries are `tenants`, `billing`, `meta`, `capi`, `attribution`, `mcp`, and `workflows`.
4. `services/ai-revenue-engine` is an isolated Python 3.12 FastAPI process.
5. `apps/edge-bridge` and `apps/web-app` are TypeScript 7. The web app is Next.js 16.5 and React 19.3. Genesis includes a health route and no screen.

The data plane is Postgres 18.7, Valkey 9.2.2, Redpanda speaking the Kafka API at the Kafka 4.4.0 KRaft wire level, ClickHouse, an optional Apache Iceberg sink, OpenTofu, OpenTelemetry, and Temporal. Images are native `linux/amd64` and `linux/arm64`.

Language dependencies stay on MIT, Apache-2.0, BSD-2-Clause, BSD-3-Clause, ISC, or MPL-2.0. GPL, AGPL, and BUSL-1.1 stay out of manifests. Redpanda remains a local image, not a linked library.

## Container License Note

Redpanda (`BUSL-1.1`) runs strictly as an unmodified internal broker over the standard Kafka wire protocol. Ingest publishes a Kafka record (`topic`, `key`, `region_id`, `workspace_id`, `traceparent`, payload). No Redpanda SDK is linked.

For a strict zero-BUSL M&A scan, replace the broker image line in `docker-compose.yml`:

```yaml
image: apache/kafka:4.4.0
```

That image is Apache Kafka 4.4.0 in KRaft mode. The application contract does not change. The process command on that service is broker-specific and stays on the Kafka listener; the Redpanda console service is optional and can be removed in the same scan.

Billing is fiat, Paddle Billing as merchant of record, 0% markup on Meta fees, tiers $49 / $129 / $249 / $349 / $699. Zero crypto.

`region_id` is `us-east`, `eu-central`, or `me-central` on every tenant table, Kafka envelope, and object prefix.

## Consequences

- A change to an invariant updates `AGENTS.md`, the validator JSON, and an ADR together.
- The revenue engine cannot import ingest or platform code.
- Replacing Redpanda later is an ADR, because the image license differs from the language-manifest allow list.
- Version pins in `AGENTS.md` are the ones genesis verified as published. A newer patch is a deliberate bump, recorded in the defect log when it corrects a pin.

## Alternatives considered

A single service binary was rejected because the revenue engine must stay isolated and the ingest path has a different runtime. Redis as the product cache was rejected in favor of Valkey. Terraform was rejected in favor of OpenTofu.
