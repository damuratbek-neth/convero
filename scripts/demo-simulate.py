#!/usr/bin/env python3
"""Send the six Mode B scenarios through local core-ingest."""

from __future__ import annotations

import hashlib
import hmac
import http.client
import json
import os
import time
import urllib.error
import urllib.request
from typing import cast

INGEST = os.environ.get("INGEST_URL", "http://127.0.0.1:8081")
PLATFORM = os.environ.get("PLATFORM_URL", "http://127.0.0.1:8082")
SECRET = os.environ.get("META_APP_SECRET", "local-dev-only")
PADDLE = os.environ.get("PADDLE_WEBHOOK_SECRET", "local-dev-only")
WORKSPACE = "11111111-1111-1111-1111-111111111111"
TRACEPARENT = "00-0123456789abcdef0123456789abcdef-0123456789abcdef-01"


def meta_body(wamid: str, text: str, stamp: str) -> bytes:
    return json.dumps(
        {
            "object": "whatsapp_business_account",
            "entry": [
                {
                    "changes": [
                        {
                            "value": {
                                "metadata": {"phone_number_id": "15550001111"},
                                "messages": [
                                    {
                                        "id": wamid,
                                        "from": "14155550100",
                                        "timestamp": stamp,
                                        "text": {"body": text},
                                    }
                                ],
                            }
                        }
                    ]
                }
            ],
        }
    ).encode("utf-8")


def sign_meta(body: bytes) -> str:
    digest = hmac.new(SECRET.encode("utf-8"), body, hashlib.sha256).hexdigest()
    return f"sha256={digest}"


def _open(request: urllib.request.Request, timeout: float) -> http.client.HTTPResponse:
    if not (request.full_url.startswith("http://") or request.full_url.startswith("https://")):
        raise ValueError("scheme")
    return cast(http.client.HTTPResponse, urllib.request.urlopen(request, timeout=timeout))  # nosec B310


def post(url: str, body: bytes, headers: dict[str, str]) -> tuple[int, dict[str, object]]:
    request = urllib.request.Request(url, data=body, headers=headers, method="POST")
    try:
        with _open(request, 10) as response:
            raw = response.read()
            return response.status, json.loads(raw.decode("utf-8"))
    except urllib.error.HTTPError as error:
        raw = error.read()
        parsed: dict[str, object]
        try:
            loaded = json.loads(raw.decode("utf-8"))
            parsed = loaded if isinstance(loaded, dict) else {"body": loaded}
        except json.JSONDecodeError:
            parsed = {"body": raw.decode("utf-8", errors="replace")}
        return error.code, parsed


def get_json(url: str) -> dict[str, object] | list[object]:
    with _open(urllib.request.Request(url), 10) as response:
        loaded = json.loads(response.read().decode("utf-8"))
        if isinstance(loaded, (dict, list)):
            return loaded
        return {"body": loaded}


def send_meta(wamid: str, text: str, stamp: str | None = None) -> tuple[int, dict[str, object]]:
    body = meta_body(wamid, text, stamp or str(int(time.time())))
    return post(
        f"{INGEST}/webhooks/meta",
        body,
        {
            "Content-Type": "application/json",
            "x-hub-signature-256": sign_meta(body),
            "x-workspace-id": WORKSPACE,
            "traceparent": TRACEPARENT,
        },
    )


def wait_until(label: str, check) -> None:
    for _ in range(20):
        if check():
            print(label, "ok")
            return
        time.sleep(1)
    raise SystemExit(f"{label} did not appear")


def main() -> None:
    status, body = send_meta("wamid.demo.a", "Pix receipt paid $50")
    if status != 200 or body.get("accepted") is not True:
        raise SystemExit(f"clear receipt {status} {body}")
    print("clear receipt accepted")

    status, body = send_meta("wamid.demo.a", "Pix receipt paid $50")
    if body.get("duplicate") is not True:
        raise SystemExit(f"duplicate was not suppressed {status} {body}")
    print("duplicate suppressed")

    status, body = send_meta("wamid.demo.c", "receipt 0.78")
    if status != 200:
        raise SystemExit(f"mid receipt {status} {body}")
    wait_until(
        "approval queue",
        lambda: "0.78" in json.dumps(get_json(f"{PLATFORM}/queue?workspace_id={WORKSPACE}")),
    )
    queue = get_json(f"{PLATFORM}/queue?workspace_id={WORKSPACE}")
    workflow_id = ""
    if isinstance(queue, list):
        for item in queue:
            if not isinstance(item, dict) or not item.get("workflow_id"):
                continue
            confidence = item.get("confidence")
            if isinstance(confidence, (int, float)) and abs(float(confidence) - 0.78) < 0.001:
                workflow_id = str(item["workflow_id"])
                break
        if workflow_id == "" :
            for item in queue:
                if isinstance(item, dict) and item.get("workflow_id"):
                    workflow_id = str(item["workflow_id"])
    approved, approval = post(
        f"{PLATFORM}/hitl",
        json.dumps(
            {
                "workflow_id": workflow_id,
                "decision": "approve",
                "confidence": 0.78,
                "workspace_id": WORKSPACE,
                "region_id": "us-east",
                "event_id": "wamid.demo.c",
            }
        ).encode("utf-8"),
        {"Content-Type": "application/json"},
    )
    if approved != 200 or approval.get("decision") != "approve":
        raise SystemExit(f"approve {approved} {approval}")
    print("approval signaled")
    wait_until(
        "approved trace",
        lambda: "CAPI HTTP 200"
        in json.dumps(get_json(f"{PLATFORM}/analytics/trace?workspace_id={WORKSPACE}&region_id=us-east")),
    )
    roas = get_json(f"{PLATFORM}/analytics/roas?workspace_id={WORKSPACE}&region_id=us-east")
    if not isinstance(roas, dict) or not roas.get("name"):
        raise SystemExit(f"roas {roas}")
    print("creative roas", roas.get("name"))

    before = json.dumps(get_json(f"{PLATFORM}/analytics/trace?workspace_id={WORKSPACE}&region_id=us-east"))
    send_meta("wamid.demo.d", "I will pay next week")
    time.sleep(2)
    after = json.dumps(get_json(f"{PLATFORM}/analytics/trace?workspace_id={WORKSPACE}&region_id=us-east"))
    if before != after:
        raise SystemExit("future intent changed the trace")
    print("future intent ignored")

    old = str(int(time.time()) - 16 * 60)
    send_meta("wamid.demo.e", "how much is it?", old)
    wait_until(
        "sales leakage",
        lambda: json.dumps(get_json(f"{PLATFORM}/analytics/xray?workspace_id={WORKSPACE}&region_id=us-east")).find(
            '"UnattributedCAPIGap":'
        )
        != -1
        and '"UnattributedCAPIGap": 0' not in json.dumps(
            get_json(f"{PLATFORM}/analytics/xray?workspace_id={WORKSPACE}&region_id=us-east")
        ),
    )

    paddle = json.dumps(
        {
            "event_id": "evt-demo-1",
            "event_type": "subscription.created",
            "data": {
                "id": "sub-demo-1",
                "status": "active",
                "items": [{"price": {"unit_price": {"amount": "4900"}}}],
                "custom_data": {"workspace_id": WORKSPACE, "region_id": "us-east"},
            },
        }
    ).encode("utf-8")
    stamp = str(int(time.time()))
    signature = hmac.new(PADDLE.encode("utf-8"), stamp.encode("utf-8") + b":" + paddle, hashlib.sha256).hexdigest()
    status, body = post(
        f"{INGEST}/webhooks/paddle",
        paddle,
        {
            "Content-Type": "application/json",
            "paddle-signature": f"ts={stamp};h1={signature}",
            "x-workspace-id": WORKSPACE,
            "traceparent": TRACEPARENT,
        },
    )
    if status != 200:
        raise SystemExit(f"paddle {status} {body}")
    wait_until(
        "live quota",
        lambda: '"WorkspaceQuota": 1' in json.dumps(get_json(f"{PLATFORM}/billing/quota?workspace_id={WORKSPACE}")),
    )
    print("demo scenarios finished")


if __name__ == "__main__":
    main()
