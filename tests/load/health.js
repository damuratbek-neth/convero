import http from "k6/http";
import { check, sleep } from "k6";

export const options = {
  vus: 1,
  duration: "30s",
  thresholds: {
    http_req_failed: ["rate<0.01"],
  },
};

export default function health() {
  const base = __ENV.BASE_URL || "http://127.0.0.1:8081";
  const response = http.get(`${base}/health`);
  check(response, {
    "status 200": (result) => result.status === 200,
  });
  sleep(1);
}
