# Architecture

CONVERO is B2B Server-Side Attribution Analytics, Conversions API Infrastructure & Revenue Telemetry SaaS.

`convero.example` is a provisional hostname. It is not a production domain.

The confidence cascade in ADR 002 runs in `ai-revenue-engine` with deterministic fakes. Sprint 4 adds the web app, Paddle quota reconciliation, and read-only MCP. Live Meta, live Paddle, and live model calls stay off.

## Bounded contexts

```mermaid
flowchart LR
  subgraph edge [Edge]
    bridge[edge-bridge Worker]
    web[web-app]
  end
  subgraph ingest [core-ingest Rust]
    sig[signature verify]
    idem[Valkey 48h]
    pii[SHA-256 and average hash]
    pub[Redpanda publish seam]
  end
  subgraph platform [core-platform Go]
    wf[Temporal workflow names]
    pkg[tenants billing meta capi attribution mcp]
  end
  subgraph data [Cell data plane]
    pg[(Postgres 18.7)]
    vk[(Valkey 9.2.2)]
    rp[(Redpanda)]
    ch[(ClickHouse)]
    ice[(Iceberg optional)]
  end
  ai[ai-revenue-engine isolated]
  bridge --> sig
  sig --> idem
  idem --> vk
  idem --> pii
  pii --> pub
  pub --> rp
  rp --> wf
  wf --> pg
  rp --> ch
  ch --> ice
  web --> pkg
  ai -. reads aggregates only after GO .-> ch
```

`ai-revenue-engine` has no client in this bootstrap. The dashed edge is the later read path, drawn so the isolation rule stays visible. The process exposes `/health` and does not import another context.

Internal calls use ConnectRPC generated from `contracts/proto/v1`. External HTTP is `contracts/openapi/v1/openapi.yaml`.

## Cell residency

Three cells, one `region_id` each:

| Cell | `region_id` | Residents |
| --- | --- | --- |
| United States | `us-east` | Postgres, Valkey, object prefix, Kafka envelope |
| Europe | `eu-central` | Postgres, Valkey, object prefix, Kafka envelope |
| Middle East and North Africa | `me-central` | Postgres, Valkey, object prefix, Kafka envelope |

A workspace is born in one cell. Child rows repeat that `region_id`. Row level security hides every other `workspace_id`. The PII vault stores envelope metadata and a wrapped data key. Ciphertext lives in the cell object prefix `{region_id}/...`. ClickHouse and the optional Iceberg sink partition by `region_id` first so compaction cannot mix cells. See ADR 004.

## Scale cube

- **X axis.** Add replicas of `core-ingest`, Temporal workers, ClickHouse, and Redpanda brokers inside one cell.
- **Y axis.** Split by bounded context and by topic. Ingest publish, platform workflows, and the isolated revenue engine scale on their own binaries.
- **Z axis.** Split by cell. `us-east`, `eu-central`, and `me-central` do not share plaintext PII or a single Postgres primary.

Genesis runs one local compose project that stands in for a single cell. OpenTofu roots under `infra/opentofu/cells/` are the three production cells, with encrypted state and no cloud resources yet.

## SPOF and circuit breakers

Breakers are a design rule. Genesis does not ship a breaker implementation. Fail closed on the money and idempotency paths.

| Dependency | Single point of failure | Breaker | When open |
| --- | --- | --- | --- |
| Postgres primary | Yes, per cell | Yes | Writes fail closed. Reads may use a replica only for data that tolerates lag. |
| Valkey | Yes, for the 48h idempotency key | Yes | Do not publish. A missed reserve can double-send. |
| Redpanda | Broker quorum per cell | Yes | Nack the ingest attempt. Do not buffer a money event in process memory. |
| ClickHouse | Analytics plane | Yes | Ingest and workflows continue. Dashboards lag. |
| Iceberg sink | Optional | Yes | ClickHouse remains the operational analytics store. |
| Temporal | Workflow plane | Yes | Ack a webhook only after the durable accept. Workflows retry inside Temporal. |
| Meta Graph | External | Yes | Back off. Messaging CAPI failures land on `capi.dispatch.dlq`. |
| Paddle | External billing | Yes | Do not grant or revoke an entitlement on an uncertain callback. |
| OTel Collector | Telemetry | Yes | Drop telemetry. Never block the request path. |

## Topics

Record keys and retention are fixed in `infra/redpanda/topics.json` and checked by `contracts/validators/check.py`.

| Topic | Key | Retention |
| --- | --- | --- |
| `meta.webhooks.raw` | `phone_number_id` | 30 days |
| `coexistence.history.sync` | `workspace_id` | 14 days |
| `web.bridge.events` | `session_hash` | 14 days |
| `revenue.signals.detected` | `workspace_id` | 30 days |
| `capi.dispatch.queue` | `dataset_id` | 7 days |
| `capi.dispatch.dlq` | `dataset_id` | 14 days |

Every published record uses the `KafkaEnvelope` in `contracts/proto/v1/common.proto`. `region_id` is required. `object_prefix` starts with that region.

## Local multi-arch data plane

`docker-compose.yml` pins Postgres 18.7, Valkey 9.2.2, Redpanda v26.1.22, Redpanda Console v2.8.20, ClickHouse 26.11.18, Temporal auto-setup 1.29.7, Temporal UI 2.58.1, and the OpenTelemetry Collector contrib 0.167.0. Each of those tags has a `linux/amd64` and a `linux/arm64` manifest. Compose sets no `platform:` key.

The Kafka wire target is Apache Kafka 4.4.0 in KRaft mode. The local broker process is Redpanda, which speaks the Kafka API. See the license note in `docs/licenses/dependency-policy.md`.

## What stays unwired for launch

- The web app reads a deterministic fixture. It does not open a live ClickHouse connection, and it does not invent `ctwa_clid`.
- Paddle checkout in the browser is a sandbox adapter. `core-ingest` still verifies the webhook HMAC. `core-platform` reconciles the five subscription and transaction events into `paddle_subscriptions`.
- MCP tools are read-only and refuse a workspace that does not match the bearer token. Raw email and phone values are redacted.
- `HumanApprovalWorkflow` waits for the `human_approval` signal. The PWA queue emits that signal. A live Temporal cluster is not required for the fixture screen.
- The Redpanda publisher remains a trait plus an envelope builder. The native client is not linked.
- Live Gemini, Deepgram, Meta, and Paddle credentials are not called from tests.
