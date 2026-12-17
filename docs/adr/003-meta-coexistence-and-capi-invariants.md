# ADR 003: Meta coexistence and CAPI invariants

Status: Accepted
Date: 2026-12-17

## Context

Meta Graph v27.0 coexistence and Conversions API quality rules are easy to regress: hashing a click id, deduplicating a messaging event that Meta will not dedup, or registering a phone that is already on the business app. The rules have to be executable checks, not only prose.

## Decision

`contracts/validators/meta_v27.json` is the machine-checked copy. `contracts/validators/check.py` fails when the file disagrees with itself, with `infra/redpanda/topics.json`, or with the migrations. `evals/golden_harness` locks the same ids.

Graph version is v27.0.

### Coexistence

Skip phone registration. Probe `GET /v27.0/{PHONE_ID}?fields=is_on_biz_app,platform_type`. Expect `is_on_biz_app` true and `platform_type` `CLOUD_API`. Then `smb_app_state_sync`, then history once, inside 24 hours. Error 2593109 is Live 7-Day Audit. Media history covers the last 14 days only.

### EMQ 9.0+

Hash `ph`, `em`, `fn`, `ln`, `ct`, `st`, `zp`, `country`, `ge`, and `db`.

- `ph` is E.164 digits. The leading plus and other formatting characters are removed before SHA-256.
- `em` is trimmed and lowercased. When the Google wave-2 flag is on, `gmail.com` and `googlemail.com` also lose dots in the local part and lose a plus alias.
- Never hash `ctwa_clid`, `fbp`, `fbc`, `client_ip_address`, `client_user_agent`, `ig_sid`, or `page_scoped_user_id`.

`services/core-ingest` implements the phone and email normalization and the never-hash guard. It does not call Meta.

### Status ads

The fallback set is `page_id`, `whatsapp_business_account_id`, and hashed `ph`. `external_id` alone is not a valid fallback.

### Dedup

Web CAPI shares `event_id` for 48 hours. That window is the Valkey TTL in core-ingest (`172800` seconds).

Messaging CAPI does not auto-dedup. The ledger table is `capi_idempotency_ledger`. Events older than 7 days are rejected. A Purchase older than 7 days is stored as `dropped_stale` with its original `event_time` and is not rewritten into a `QualifiedLead`. `QualifiedLead` stays the separate long-cycle event from value-based optimization.

### Telemetry firewall

A health-safe flag strips PHI from CAPI custom parameters. The flag is data in the validator. `internal/capi` strips those parameters when the flag is set.

### Data deletion

Meta `signed_request` is verified with HMAC-SHA256. Key material is shredded in KMS. The HTTP response carries `url` and `confirmation_code`. The ingest crate verifies the signature shape. It does not call a KMS.

### Identity graph

`identity_graph` already has `gclid`, `gbraid`, `wbraid`, and `ttclid`.

## Consequences

- A Meta rule change edits the JSON, this ADR, and `AGENTS.md` in one diff, then adds a defect-log row if the old rule was wrong.
- Hashing a never-hash field is a failed ingest, not a warning.
- `CoexistenceOnboardingWorkflow`, `CoexistenceHeartbeatGuardian`, and `WabaQualityMonitor` run as Temporal workflows. Graph calls sit behind activities. Phone registration stays out of the onboarding path.

## Alternatives considered

Leaving the rules only in this ADR was rejected. A JSON file plus a checker survives a rewrite of the prose.
