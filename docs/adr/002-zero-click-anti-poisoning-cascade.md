# ADR 002: Zero-click anti-poisoning cascade

Status: Accepted
Date: 2026-12-17

## Context

Revenue signals can be poisoned by partial receipts, forwarded screenshots, and duplicate webhooks. A later dispatcher needs a written cascade so Tier 3 cannot send a conversion that a human should have seen. Genesis must record the cascade without implementing it.

## Decision

`services/ai-revenue-engine` computes the cascade with deterministic fakes. It does not call a live model and it does not hold an API key.

| Tier | Rule |
| --- | --- |
| Tier 0 | Confidence 1.00. Payment webhooks. |
| Tier 1 | Regex plus perceptual hash. |
| Tier 2 | Multimodal review. |
| Tier 3 | Dispatch only when confidence is at least 0.94 and the amount is inside 0.15x to 6.0x of the rolling median average order value. |
| Human review | Confidence from 0.65 through 0.93 goes to `HumanApprovalWorkflow`. |
| Ignore | Confidence below 0.65 is ignored. |

CAPI dispatch pace is 20 messages per second per `phone_number_id`.

Value-based optimization uses `PredictedValue = P(Sale) * E[AOV]`.

`HumanApprovalWorkflow` is the named Temporal type for the human-review band. The workflow function returns a skeleton error. It does not apply the band.

## Consequences

- The tier table is implemented in `services/ai-revenue-engine` and locked by `evals/golden_harness`.
- The pace limit stays a dispatcher rule in core-platform. The ingest service does not throttle.
- `PredictedValue = P(Sale) * E[AOV]` is the proactive QualifiedLead score for the 15 to 60 minute window. It is not a rewrite of a stale Purchase.

## Alternatives considered

Encoding the thresholds in `contracts/validators/meta_v27.json` was rejected so a config loader cannot look like an implementation. The numbers live here.
