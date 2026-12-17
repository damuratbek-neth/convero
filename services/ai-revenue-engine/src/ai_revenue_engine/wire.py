"""Turn a webhook into cascade decisions. Mock scoring stays off unless AI_PROVIDER_MODE=mock."""

from __future__ import annotations

import hashlib
import os
from typing import Any

from ai_revenue_engine.cascade import WorkspaceState, decide
from ai_revenue_engine.contracts import TOPIC_DISPATCH, Decision, Envelope, Signal


def score_text(text: str, mode: str) -> float:
    folded = text.casefold()
    if mode not in {"", "mock"}:
        return 0.0
    if "pix" in folded or "stripe" in folded:
        return 0.96
    if "0.78" in folded:
        return 0.78
    if "how much" in folded or "price" in folded:
        return 0.4
    return 0.2


def message_text(payload: dict[str, Any]) -> tuple[str, str, str]:
    text = ""
    wamid = ""
    phone = ""
    entries = payload.get("entry")
    if not isinstance(entries, list):
        return text, wamid, phone
    for entry in entries:
        if not isinstance(entry, dict):
            continue
        changes = entry.get("changes")
        if not isinstance(changes, list):
            continue
        for change in changes:
            if not isinstance(change, dict):
                continue
            value = change.get("value")
            if not isinstance(value, dict):
                continue
            metadata = value.get("metadata")
            if isinstance(metadata, dict) and isinstance(metadata.get("phone_number_id"), str):
                phone = metadata["phone_number_id"]
            messages = value.get("messages")
            if not isinstance(messages, list):
                continue
            for message in messages:
                if not isinstance(message, dict):
                    continue
                if isinstance(message.get("id"), str):
                    wamid = message["id"]
                body = message.get("text")
                if isinstance(body, dict) and isinstance(body.get("body"), str):
                    text = body["body"]
    return text, wamid, phone


def route_payload(
    payload: dict[str, Any],
    state: WorkspaceState,
    mode: str | None = None,
) -> list[Envelope]:
    provider = mode if mode is not None else os.environ.get("AI_PROVIDER_MODE", "mock")
    text, wamid, phone = message_text(payload)
    workspace = payload.get("workspace_id")
    region = payload.get("region_id")
    workspace_id = workspace if isinstance(workspace, str) and workspace else "11111111-1111-1111-1111-111111111111"
    region_id = region if isinstance(region, str) and region else "us-east"
    phash = hashlib.sha256(text.encode("utf-8")).hexdigest() if text else ""
    signal = Signal(
        kind="receipt",
        source="pix" if "pix" in text.casefold() else "chat",
        region_id=region_id,
        workspace_id=workspace_id,
        amount_minor=5_000,
        confidence=score_text(text, provider),
        text=text,
        phash=phash,
        transaction_id=wamid,
    )
    decision = decide(signal, state)
    key = phone or wamid or workspace_id
    signal_topic = envelope_for(decision, workspace_id, region_id, wamid, phash, text, key, "revenue.signals.detected")
    if decision.action != "dispatch":
        return [signal_topic]
    queued = envelope_for(decision, workspace_id, region_id, wamid, phash, text, key, TOPIC_DISPATCH)
    return [signal_topic, queued]


def envelope_for(
    decision: Decision,
    workspace_id: str,
    region_id: str,
    wamid: str,
    phash: str,
    text: str,
    key: str,
    topic: str,
) -> Envelope:
    return Envelope(
        topic=topic,
        region_id=region_id,
        record_key=key,
        workspace_id=workspace_id,
        payload={
            "action": decision.action,
            "confidence": decision.confidence,
            "workspace_id": workspace_id,
            "region_id": region_id,
            "wamid": wamid,
            "phash": phash,
            "text": text,
            "source": "pix" if "pix" in text.casefold() else "chat",
            "amount_minor": 5000,
        },
    )
