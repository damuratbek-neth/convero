# Launch readiness

Sprint 4 is `feat/sprint-4-web-paddle-mcp`, based on `4b45e2b2d00f0d8ef9e7ed26b06375325984cb6b`. `main` was not updated. No pull request was opened. The repository was not published.

The checks below ran on this machine on 17 Dec 2026 at about 21:48 (Asia/Bishkek).

## Live on this machine

Passed:

- `buf lint` and `buf generate` from `contracts/`
- `tsc --noEmit` for `apps/web-app` and `apps/edge-bridge`
- Next.js 16.5.3 production build. The process that Playwright hit was the portable standalone server, `node .next/standalone/server.js`, not a Vercel deploy.
- Playwright, 2 tests: public pages, the annual pricing toggle, Embedded Signup copy, X-Ray, Creative ROAS, Live Dollar Trace, the PWA approve and reject actions, the agency workspace switch and CNAME states, and mocked Paddle checkout quotas for card, Apple Pay Express, Google Pay Express, Pix Automático, and Mada
- Edge tests. `GET /t.js` is 796 bytes gzipped, under the 3072 byte cap. The Worker sets the HttpOnly cookie. `_fbc` is `fb.1.<epoch_ms>.<fbclid>`. The tag delegates `wa.me` and `ig.me` clicks, keeps an existing `text` query, and sends the session event with `sendBeacon` or `fetch` keepalive.
- ruff, `mypy --strict`, bandit
- pytest for the revenue engine and the golden harness
- golden gate: `golden harness ok (62 cases)`
- `go test ./...`, including the Postgres Paddle reconciliation test on the local database
- golangci-lint 2.16.0 and gosec 2.30.0
- `cargo test` and clippy with `-D warnings`
- AUP lint, license check, gitleaks 8.30.1
- `scripts/data-plane-check.sh` with `SKIP_CLICKHOUSE=1` on the local Postgres. Migration `0003_product_surface.sql` applied and rolled down with `0002` and `0001`.

## Not run here

- GitHub Actions. `.github/workflows/ci.yml` runs on `main` and on pull requests. This branch is neither.
- The workflow's `postgres:18.7` and `clickhouse/clickhouse-server:26.11.18` services. This machine has no Docker daemon, so those images never booted. ClickHouse was skipped.
- Live Meta Graph, live Paddle, live Gemini, and live Deepgram. Checkout, onboarding, X-Ray, and the model cascade stay on fixtures and fakes.

## Before a public launch

(a) Leave `agent_temp` for a standard GitHub repository. Publish or transfer the history, then let the existing workflow run on pull requests. That is the run that boots `postgres:18.7` and ClickHouse `26.11.18`. The local data-plane script is not a substitute for those images.

(b) Stand up staging on GCP and Cloudflare. Deploy core-ingest, core-platform, the edge Worker, and the standalone web server. Fill the values in `.env.example`: `APP_DOMAIN`, `DATABASE_URL`, `CLICKHOUSE_URL`, `VALKEY_URL`, `KAFKA_BROKERS`, `TEMPORAL_ADDRESS`, the `META_*` secrets, the `PADDLE_*` secrets, `GEMINI_API_KEY`, `DEEPGRAM_API_KEY`, `KMS_*`, and `OIDC_*`. Confirm `Set-Cookie` on the real hostname.

(c) Meta Tech Provider and App Review. Record 1080p screencasts of Embedded Signup v4, coexistence without phone registration, the X-Ray with an empty `ctwa_clid`, and data deletion. The screen in this branch does not call Meta, and it does not invent a historical click id.

(d) Paddle seller verification (KYC). `/terms` names Paddle as the Merchant of Record. The browser checkout is a sandbox adapter. After KYC, set the client token, webhook secret, and price ids. Replay `subscription.created`, `subscription.updated`, `subscription.canceled`, `subscription.past_due`, and `transaction.completed` through the core-ingest HMAC check into the idempotent `paddle_subscriptions` quotas.

(e) The 200+ live receipt and voice eval. The 62-case gate checks deterministic routing and contracts. It does not call a model. Pre-launch QA still needs a separate set of more than 200 real receipts and voice notes against live LLM and STT providers. Do not treat the CI gate as that eval.

Final MVP review waits. Do not start another sprint from this branch until that review.
