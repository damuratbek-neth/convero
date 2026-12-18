#!/usr/bin/env python3
"""Tiny cell object store. Keys must start with a region prefix. Not a cloud bucket."""

from __future__ import annotations

from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import unquote

OBJECTS: dict[str, bytes] = {}
REGIONS = ("us-east/", "eu-central/", "me-central/")


class Handler(BaseHTTPRequestHandler):
    def do_PUT(self) -> None:  # noqa: N802
        key = unquote(self.path.lstrip("/"))
        if not key.startswith(REGIONS):
            self.send_response(400)
            self.end_headers()
            return
        length = int(self.headers.get("Content-Length", "0"))
        OBJECTS[key] = self.rfile.read(length)
        self.send_response(201)
        self.end_headers()

    def do_GET(self) -> None:  # noqa: N802
        key = unquote(self.path.lstrip("/"))
        body = OBJECTS.get(key)
        if body is None:
            self.send_response(404)
            self.end_headers()
            return
        self.send_response(200)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, fmt: str, *args: object) -> None:
        return


def main() -> None:
    ThreadingHTTPServer(("0.0.0.0", 9000), Handler).serve_forever()


if __name__ == "__main__":
    main()
