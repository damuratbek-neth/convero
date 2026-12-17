# Load plan

k6 runs against the local compose network. It does not target Meta, Paddle, or a customer workspace.

`health.js` is the smoke script. One virtual user calls `GET /health` on core-ingest for 30 seconds and requires the failure rate to stay under 1 percent.

`ingest.js` posts signed WhatsApp webhooks at 20 arrivals per second, one `phone_number_id`, and requires `http_req_duration` p95 under 15ms against the loopback broker mock. That number is broker-acked latency. A live Valkey and Kafka pair is a separate measurement. It does not call Meta. Success is HTTP 200.

The local stages stay inside one cell:

| Stage | Virtual users | Duration | Intent |
| --- | --- | --- | --- |
| Smoke | 1 | 30s | Health route answers |
| Steady | 10 | 2m | Idempotency reserve stays unique |
| Cap | 20 per phone_number_id | 2m | Matches the CAPI pace in ADR 002 |

`ingest.js` locks the cap stage: `http_req_failed` under 1 percent, and `http_req_duration` p95 under 15ms. Do not raise the cap above 20 messages per second per `phone_number_id`.

Run the smoke when the ingest skeleton is listening:

```bash
BASE_URL=http://127.0.0.1:8081 k6 run tests/load/health.js
META_APP_SECRET=test-secret BASE_URL=http://127.0.0.1:8081 k6 run tests/load/ingest.js
```
