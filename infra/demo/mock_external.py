"""Local sink for Meta Graph, CAPI, and Paddle. Logs the body and returns HTTP 200."""

from __future__ import annotations

import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer


class Handler(BaseHTTPRequestHandler):
    def do_GET(self) -> None:
        if self.path.startswith("/v27.0/") and "fields=" in self.path:
            self._json({"is_on_biz_app": True, "platform_type": "CLOUD_API"})
            return
        self._json({"status": "ok"})

    def do_POST(self) -> None:
        length = int(self.headers.get("Content-Length", "0"))
        body = self.rfile.read(length)
        print(self.path, body.decode("utf-8", errors="replace"), flush=True)
        if self.path.endswith("/events"):
            self._json({"events_received": 1, "emq": 9.1})
            return
        self._json({"status": "ok"})

    def log_message(self, format: str, *args: object) -> None:
        print(format % args, flush=True)

    def _json(self, payload: dict[str, object]) -> None:
        raw = json.dumps(payload).encode("utf-8")
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)


if __name__ == "__main__":
    ThreadingHTTPServer(("0.0.0.0", 8090), Handler).serve_forever()
