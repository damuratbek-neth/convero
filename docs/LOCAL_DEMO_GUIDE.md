# Local Mode B demo

Run this from the repository root on Windows ARM64 or WSL2. Images are multi-arch. Compose does not pin `platform`.

```powershell
copy .env.demo.example .env
make demo-up
make demo-seed
make demo-simulate
```

`make demo-logs` follows the service logs. `make demo-down` stops the stack.

The web app is `http://localhost:3000`. Sign in with the mock provider. That provider is allowed because `APP_ENV=development`. Production still refuses it. The session cookie sets `Secure` only when the request is `https`. The browser stays on this origin, so the app does not add a CORS allowlist.

## Ports

| Service | URL |
| --- | --- |
| web-app | http://localhost:3000 |
| core-ingest | http://localhost:8081 |
| core-platform | http://localhost:8082 |
| ai-revenue-engine | http://localhost:8083 |
| mock-external | http://localhost:8090 |
| Postgres | localhost:5432 |
| Valkey | localhost:6379 |
| Redpanda Kafka | localhost:19092 |
| Redpanda HTTP | http://localhost:18082 |
| ClickHouse HTTP | http://localhost:8123 |
| Temporal | localhost:7233 |
| Temporal UI | http://localhost:8089 |
| Redpanda Console | http://localhost:8088 |

## Live versus mocked

| Path | Mode B |
| --- | --- |
| Webhook ingest, Valkey idempotency, Kafka publish | Live core-ingest and Redpanda |
| Cascade scoring | Live process, `AI_PROVIDER_MODE=mock` |
| ClickHouse reads and writes | Live ClickHouse |
| Human approval signal | Live Temporal |
| Paddle quota row | Live Postgres after the signed webhook |
| Meta Graph and CAPI | `mock-external`, HTTP 200 JSON |
| Gemini and Deepgram | Not called while `AI_PROVIDER_MODE=mock` |
| OIDC and Paddle Billing | Not called |

`make demo-simulate` posts six signed cases: a clear Pix receipt, a duplicate `wamid`, a 0.78 receipt plus an approve signal, a future-pay message, a price question older than 15 minutes, and `subscription.created`.

## Production lock

`prodguard.Block` still refuses to boot when `APP_ENV=production` or `NODE_ENV=production` and any of `DATABASE_URL`, `CLICKHOUSE_URL`, `TEMPORAL_ADDRESS`, `PADDLE_WEBHOOK_SECRET`, `META_APP_SECRET`, `META_GRAPH_BASE_URL`, or `KAFKA_HTTP_URL` is empty. `CONVERO_FIXTURES=1`, `UI_FIXTURE=1`, and `AUTH_PROVIDER=mock` also refuse to boot in production.

Resolved by this branch when those values point at real services: ClickHouse readers, Kafka HTTP publish, Temporal approval, Postgres quotas, and the Meta Graph client.

Still waiting on live keys: a real `META_GRAPH_BASE_URL`, a real Paddle webhook secret, Gemini and Deepgram base URLs with `AI_PROVIDER_MODE` unset, and an OIDC issuer. The first full ARM64 compose run of Postgres 18.7 and ClickHouse 26.11.18 was not executed in the cloud build that produced this branch.
