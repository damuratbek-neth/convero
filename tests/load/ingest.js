import http from "k6/http";
import crypto from "k6/crypto";
import { check } from "k6";

// p95 < 15ms measures broker-acked latency. This script hits the in-process
// loopback mock: acks=all returns as soon as the handler's 2s ack budget
// (under Meta's 3s) is satisfied locally. A live Valkey 9.2.2 and Kafka pair
// is a different measurement and is not this threshold.

const secret = __ENV.META_APP_SECRET || "test-secret";
const workspace = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa";
const base = __ENV.BASE_URL || "http://127.0.0.1:8081";

export const options = {
  scenarios: {
    cap: {
      executor: "constant-arrival-rate",
      rate: 20,
      timeUnit: "1s",
      duration: "15s",
      preAllocatedVUs: 5,
      maxVUs: 20,
    },
  },
  thresholds: {
    http_req_failed: ["rate<0.01"],
    http_req_duration: ["p(95)<15"],
    checks: ["rate>0.99"],
  },
};

export default function () {
  const id = `${__VU}-${__ITER}`;
  const body = JSON.stringify({
    object: "whatsapp_business_account",
    entry: [
      {
        changes: [
          {
            value: {
              metadata: { phone_number_id: "15550001111" },
              messages: [
                {
                  id: `wamid.${id}`,
                  from: "14155550100",
                  timestamp: "1700000000",
                  text: { body: "hi" },
                },
              ],
            },
          },
        ],
      },
    ],
  });
  const mac = crypto.hmac("sha256", secret, body, "hex");
  const res = http.post(`${base}/webhooks/meta`, body, {
    headers: {
      "Content-Type": "application/json",
      "X-Hub-Signature-256": `sha256=${mac}`,
      "X-Workspace-Id": workspace,
      traceparent: "00-0123456789abcdef0123456789abcdef-0123456789abcdef-01",
    },
  });
  check(res, { accepted: (r) => r.status === 200 });
}
