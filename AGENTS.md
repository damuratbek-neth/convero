# CONVERO constitution

CONVERO is B2B Server-Side Attribution Analytics, Conversions API Infrastructure & Revenue Telemetry SaaS.

The hostname `convero.example` is provisional. It is not a production domain.

Sprint 5 wires ClickHouse, Temporal, Kafka HTTP, and the Meta Graph client. Mode B runs them locally. Final MVP review waits. The hostname, when a default is required, comes from `APP_DOMAIN`.

## Versions

| Pin | Value |
| --- | --- |
| Rust | 1.100.1, edition 2024 |
| Go | 1.27.5 |
| Python | 3.12+ |
| TypeScript | 7.0.2 |
| React | 19.3.1 |
| Next.js | 16.5.3 |
| Postgres | 18.7 |
| Valkey | 9.2.2 |
| Redpanda | v26.1.22, Kafka API aimed at Kafka 4.4.0 KRaft |
| ClickHouse | 26.11.18 |
| Temporal Go SDK | v1.53.0 |
| Temporal compose | auto-setup 1.29.7, UI 2.58.1 |
| OpenTelemetry Collector | 0.167.0 |
| OpenTofu | 1.13.11 |
| buf | 1.76.0 |

Record any later substitution in the architecture verification report and in the defect log below.

## Five bounded contexts

One monorepo. Data and packages do not cross these boundaries except through `contracts/`.

| Path | Runtime | Genesis scope |
| --- | --- | --- |
| `contracts/` | Protobuf v3, ConnectRPC, OpenAPI 3.1 | Schemas, topic keys, Meta v27.0 validators |
| `services/core-ingest` | Rust 1.100.1, axum, tokio | Meta and payment webhooks, two-phase Valkey idempotency, broker ack before HTTP 200 |
| `services/core-platform` | Go 1.27.5, Temporal SDK | Coexistence workflows, CAPI dispatch, data deletion stored in Postgres, Marketing API accumulator off by default |
| `services/ai-revenue-engine` | Python 3.12, FastAPI | Cascade, model router, leakage. No live model keys |
| `apps/edge-bridge` | TypeScript 7, Cloudflare Workers | First-party tag, Durable Object session, bridge events |
| `apps/web-app` | TypeScript 7, React 19.3, Next.js 16.5 | Health route only, no screens |

Platform packages, and only these, own their names: `internal/tenants`, `internal/billing`, `internal/meta`, `internal/capi`, `internal/attribution`, `internal/mcp`, `internal/workflows`.

Workflow type names, and only these, are registered as stubs: `CoexistenceOnboardingWorkflow`, `CoexistenceHeartbeatGuardian`, `WabaQualityMonitor`, `CapiDispatchWorkflow`, `HumanApprovalWorkflow`.

## Region and tenancy

`region_id` is one of `us-east`, `eu-central`, `me-central`. It is present on every tenant table, every Kafka envelope, and every object prefix. Postgres row level security keys off `app.workspace_id`. Cells do not share plaintext PII.

## Stack rules

- Cache is Valkey. The ingest client speaks the Valkey wire protocol.
- Infrastructure as code is OpenTofu (MPL-2.0). State is encrypted. Cells are us, eu, and mena.
- Images are multi-arch `linux/amd64` and `linux/arm64`. Do not pin `platform: linux/amd64` or any other single-arch override that would emulate x86.
- Money is fiat through Paddle Billing as merchant of record. Markup on Meta fees is 0%. Tiers are $49, $129, $249, $349, and $699. Zero crypto.
- Dependency licenses: MIT, Apache-2.0, BSD-2-Clause, BSD-3-Clause, ISC, MPL-2.0. Reject GPL, AGPL, BUSL-1.1, and SSPL in language manifests. Redpanda and Redpanda Console ship as named local images under BUSL-1.1. Do not vendor their source and do not link them into a service module. See `docs/licenses/dependency-policy.md`.

## Paddle acceptable use

April 2026 acceptable use, everywhere in the product including comments and agent replies:

- Zero bulk messaging.
- Zero WhatsApp broadcasts.
- Zero cold outreach.
- Zero automatic direct messages.

## Meta Graph v27.0 invariants

The machine-checked copy is `contracts/validators/meta_v27.json`. `contracts/validators/check.py` fails the build when that file, the topic list, or the migrations drift. ADR 003 explains the rules. Encode a change in the JSON, the ADR, and this section in the same diff.

1. Coexistence skips phone registration. `GET /v27.0/{PHONE_ID}?fields=is_on_biz_app,platform_type` expects `is_on_biz_app=true` and `platform_type=CLOUD_API`. Run `smb_app_state_sync`, then history once, inside 24 hours. Error 2593109 maps to Live 7-Day Audit. Media history is the last 14 days.
2. EMQ 9.0+ hashes `ph`, `em`, `fn`, `ln`, `ct`, `st`, `zp`, `country`, `ge`, and `db`. `ph` is E.164 digits with the leading plus removed. `em` is trimmed and lowercased. Google wave-2 also strips dots and plus aliases on gmail.com and googlemail.com. Never hash `ctwa_clid`, `fbp`, `fbc`, `client_ip_address`, `client_user_agent`, `ig_sid`, or `page_scoped_user_id`.
3. Status ads fallback needs `page_id`, `whatsapp_business_account_id`, and hashed `ph`. `external_id` alone is not sufficient.
4. Web CAPI shares `event_id` for 48 hours. Messaging CAPI has no automatic dedup. Persist `capi_idempotency_ledger`. Reject events older than 7 days. A Purchase older than 7 days is `dropped_stale` with its original `event_time` and is not rewritten into `QualifiedLead`. `QualifiedLead` is the separate value-based optimization event. Production startup fails when the Postgres ledger is not configured. `MemoryLedger` is only available through `NewEngineWithLedger`.
5. The health-safe telemetry firewall strips PHI from CAPI custom parameters.
6. Meta data deletion uses `signed_request` HMAC-SHA256, shreds keys in KMS, and returns `url` plus `confirmation_code`.
7. The identity graph already stores `gclid`, `gbraid`, `wbraid`, and `ttclid`.

## Cascade

The CAPI token bucket enforces 20 messages per second per `phone_number_id`. The confidence cascade and `PredictedValue = P(Sale) * E[AOV]` are implemented in `services/ai-revenue-engine`. ADR 002 is the rule source.

## Topics

| Topic | Record key | Retention |
| --- | --- | --- |
| `meta.webhooks.raw` | `phone_number_id` | 30 days |
| `coexistence.history.sync` | `workspace_id` | 14 days |
| `web.bridge.events` | `session_hash` | 14 days |
| `revenue.signals.detected` | `workspace_id` | 30 days |
| `capi.dispatch.queue` | `dataset_id` | 7 days |
| `capi.dispatch.dlq` | `dataset_id` | 14 days |

Source of truth: `infra/redpanda/topics.json`.

## Plan before diff

Before editing code or schema:

1. Name the bounded context and the invariant you will touch.
2. List the files. Include the validator JSON and an ADR when an invariant changes.
3. State what will stay out of the diff. Genesis work does not add screens, billing flows, dispatch, or model inference.
4. Then edit.

A diff that skips this plan is incomplete even if it compiles.

## Definition of done

- `buf lint contracts` passes, and `buf generate` succeeds.
- Postgres migrations have a down script. `0001_init_schema.sql`, `0002_capi_dropped_stale.sql`, and `0003_product_surface.sql` are frozen. Later schema changes are append-only files such as `0004_*.sql` with a matching `.down.sql`. Every tenant table has `region_id` and row level security on `workspace_id`.
- `services/core-platform` production startup fails if `capi_idempotency_ledger` is not configured in Postgres. It does not fall back to `MemoryLedger`.
- ClickHouse tables are partitioned MergeTree tables.
- `region_id` is on the Kafka envelope and on object prefixes.
- `python3 contracts/validators/check.py` and `python3 evals/golden_harness/gate.py` pass.
- `python3 scripts/license-check.py` passes.
- Rust clippy, `golangci-lint`, `tsc`, ruff, and mypy pass for the skeletons that exist.
- gitleaks and the SAST steps in `.github/workflows/ci.yml` pass.
- Schemas, contracts, and config contain no unfinished markers.
- No new GPL, AGPL, BUSL-1.1, or SSPL language dependency.
- Sprint 4 is the MVP UI, Paddle reconciliation, and read-only MCP. Final MVP review waits.

## How to update this file when a defect is caught

1. Add a row to the defect log. Keep the old row. Do not rewrite history.
2. Write the date, the false assumption, the corrected rule, and the validator, test, or migration that locks the correction.
3. Update the invariant section, `contracts/validators/meta_v27.json`, and the matching ADR in the same change.
4. If the defect was a bad version pin, record the old pin, the new pin, and why the old one was wrong.

## Defect log

| Date | Assumption that failed | Corrected rule | Lock |
| --- | --- | --- | --- |
| 2026-12-17 | None recorded at genesis. | This log starts empty. | `contracts/validators/check.py` |
| 2026-12-17 | Go 1.27.4 was pinned while the 1.27.5 security patch was already published. | Go is 1.27.5 in `go.mod`, CI, Dockerfiles, and this file. | `.github/workflows/ci.yml` |
| 2026-12-17 | A Purchase older than 7 days was rewritten into a fresh QualifiedLead. | Record `dropped_stale` and the original `event_time`. QualifiedLead stays the separate VBO event. | `db/postgres/migrations/0002_capi_dropped_stale.sql` |
| 2026-12-17 | A helper that rewrote `wa.me` links was treated as part of the served tag. | `GET /t.js` delegates clicks, preserves `text` with URLSearchParams, and beacons before navigation. The Worker sets the HttpOnly cookie and `_fbc` as `fb.1.<epoch_ms>.<fbclid>`. | `apps/edge-bridge/test/bridge.test.ts` |

## Agent conduct

Read this file and `.antigravity/rules.md` before a change. Prefer the validator and the ADRs over memory. Do not invent a production domain. Feature work lands on a branch and a pull request. Do not push that work to main.
