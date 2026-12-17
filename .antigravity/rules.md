# CONVERO agent rules

Read `AGENTS.md` before any diff. This file is the short constitution. If the two disagree, stop and repair `AGENTS.md` first.

## Hard stop

Sprint 3 covers the edge bridge and the revenue cascade. The Marketing API accumulator stays off unless `META_ACCUMULATOR_ENABLED=true`. No UI screens. Sprint 4 waits for review. Production platform startup fails without the Postgres CAPI ledger.

Positioning copy, and only this sentence when a description is required: "B2B Server-Side Attribution Analytics, Conversions API Infrastructure & Revenue Telemetry SaaS".

Hostname, when one is required: the `APP_DOMAIN` environment value. The provisional default is `convero.example`. Do not invent a production domain.

## Contexts

- `contracts/` owns Protobuf, ConnectRPC, OpenAPI 3.1, and the Meta v27.0 validator.
- `services/core-ingest` is Rust 1.100.1 edition 2024. Webhook verify, Valkey 48h idempotency, SHA-256 PII, average hash, Kafka record queue.
- `services/core-platform` is Go 1.27.5 plus the Temporal SDK. Packages: `tenants`, `billing`, `meta`, `capi`, `attribution`, `mcp`, `workflows`. Workflow names stay registered. Data deletion and the flagged-off Marketing API accumulator live in `meta`.
- `services/ai-revenue-engine` is an isolated Python 3.12 FastAPI process.
- `apps/edge-bridge` is a TypeScript 7 Cloudflare Worker skeleton.
- `apps/web-app` is TypeScript 7, React 19.3, Next.js 16.5. Health route only.

Workflow names: `CoexistenceOnboardingWorkflow`, `CoexistenceHeartbeatGuardian`, `WabaQualityMonitor`, `CapiDispatchWorkflow`, `HumanApprovalWorkflow`.

## Invariants you do not weaken

- `region_id` is `us-east`, `eu-central`, or `me-central` on every tenant table, Kafka envelope, and object prefix.
- Postgres row level security uses `workspace_id`.
- Cache is Valkey 9.2.2. IaC is OpenTofu. State is encrypted.
- Ship `linux/amd64` and `linux/arm64` images. No x86 emulation pin.
- Fiat only, Paddle Billing merchant of record, 0% markup on Meta fees. Tiers $49 / $129 / $249 / $349 / $699. Zero crypto.
- Licenses in language manifests: MIT, Apache-2.0, BSD-2-Clause, BSD-3-Clause, ISC, MPL-2.0. No GPL, AGPL, BUSL-1.1, or SSPL. Do not vendor Redpanda source.
- Paddle acceptable use, April 2026, including comments: zero bulk messaging, zero WhatsApp broadcasts, zero cold outreach, zero auto-DM.
- Meta v27.0 rules live in `contracts/validators/meta_v27.json` and ADR 003. Never hash `ctwa_clid`, `fbp`, `fbc`, `client_ip_address`, `client_user_agent`, `ig_sid`, or `page_scoped_user_id`.
- The confidence cascade is implemented in `services/ai-revenue-engine` from ADR 002. It does not send bulk messages, broadcasts, or automatic direct messages.

## Plan before diff

1. Name the context and the invariant.
2. List files, including the validator and an ADR when the invariant changes.
3. Say what the diff will leave untouched.
4. Then edit.

## Definition of done

Buf lint, migrations with a down script, `region_id` plus row level security, the validator, the golden gate, the license check, clippy, golangci-lint, tsc, ruff, mypy, gitleaks, and SAST. Schemas, contracts, and config ship finished. No screens.

## When a defect is caught

Add a defect-log row in `AGENTS.md`. Keep the old row. Name the false assumption, the corrected rule, and the test or validator that locks it. Update the JSON validator and the ADR in the same change.
