"""Health route. Scoring lives in the cascade modules and does not send messages."""

from __future__ import annotations

import http.client
import json
import os
import threading
import time
import urllib.request
from collections.abc import AsyncIterator
from contextlib import asynccontextmanager
from typing import cast

from fastapi import FastAPI

from ai_revenue_engine.boot import production_block
from ai_revenue_engine.cascade import WorkspaceState
from ai_revenue_engine.contracts import Envelope
from ai_revenue_engine.wire import route_payload


def _open(request: urllib.request.Request, timeout: float) -> http.client.HTTPResponse:
    if not (request.full_url.startswith("http://") or request.full_url.startswith("https://")):
        raise ValueError("scheme")
    return cast(http.client.HTTPResponse, urllib.request.urlopen(request, timeout=timeout))  # nosec B310


def _publish(base: str, item: Envelope) -> None:
    body = json.dumps({"records": [{"key": item.record_key, "value": item.payload}]}).encode("utf-8")
    request = urllib.request.Request(
        f"{base}/topics/{item.topic}",
        data=body,
        headers={"Content-Type": "application/vnd.kafka.json.v2+json"},
        method="POST",
    )
    with _open(request, 5) as response:
        response.read()


def consume_loop(stop: threading.Event) -> None:
    base = os.environ.get("KAFKA_HTTP_URL", "").rstrip("/")
    if not base:
        return
    state = WorkspaceState()
    group = "convero-ai"
    instance = "ai-1"
    create = json.dumps({"name": instance, "format": "json", "auto.offset.reset": "earliest"}).encode("utf-8")
    with _open(
        urllib.request.Request(
            f"{base}/consumers/{group}",
            data=create,
            headers={"Content-Type": "application/vnd.kafka.v2+json"},
            method="POST",
        ),
        5,
    ) as created:
        created.read()
    subscribe = json.dumps({"topics": ["meta.webhooks.raw", "web.bridge.events"]}).encode("utf-8")
    with _open(
        urllib.request.Request(
            f"{base}/consumers/{group}/instances/{instance}/subscription",
            data=subscribe,
            headers={"Content-Type": "application/vnd.kafka.v2+json"},
            method="POST",
        ),
        5,
    ) as subscribed:
        subscribed.read()
    while not stop.is_set():
        poll = urllib.request.Request(
            f"{base}/consumers/{group}/instances/{instance}/records",
            headers={"Accept": "application/vnd.kafka.json.v2+json"},
        )
        with _open(poll, 5) as response:
            raw = response.read()
        rows = json.loads(raw.decode("utf-8"))
        if not isinstance(rows, list) or not rows:
            time.sleep(0.3)
            continue
        for row in rows:
            if not isinstance(row, dict):
                continue
            value = row.get("value")
            payload = value if isinstance(value, dict) else {}
            nested = payload.get("payload")
            if isinstance(nested, dict):
                payload = {**payload, **nested}
            for item in route_payload(payload, state):
                _publish(base, item)


@asynccontextmanager
async def lifespan(_: FastAPI) -> AsyncIterator[None]:
    blocked = production_block()
    if blocked:
        raise RuntimeError(blocked)
    stop = threading.Event()
    thread: threading.Thread | None = None
    if os.environ.get("KAFKA_HTTP_URL"):
        thread = threading.Thread(target=consume_loop, args=(stop,), daemon=True)
        thread.start()
    yield
    stop.set()
    if thread is not None:
        thread.join(timeout=1)


app = FastAPI(
    title="CONVERO ai-revenue-engine",
    version="0.0.0",
    description="Revenue cascade. No bulk messaging, broadcasts, or automatic direct messages.",
    lifespan=lifespan,
)


@app.get("/health")
def health() -> dict[str, str]:
    return {"status": "ok", "service": "ai-revenue-engine"}
