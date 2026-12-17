"""Typed records aligned with contracts/proto/v1."""

from __future__ import annotations

from dataclasses import dataclass, field

REGIONS = frozenset({"us-east", "eu-central", "me-central"})
TOPIC_DISPATCH = "capi.dispatch.queue"
TOPIC_BRIDGE = "web.bridge.events"


@dataclass
class Envelope:
    topic: str
    region_id: str
    record_key: str
    workspace_id: str
    payload: dict[str, object] = field(default_factory=dict)

    def valid(self) -> bool:
        return self.region_id in REGIONS and self.topic != "" and self.record_key != ""


@dataclass
class Signal:
    kind: str
    source: str = ""
    region_id: str = ""
    workspace_id: str = ""
    order_id: str = ""
    amount_minor: int = 0
    currency: str = "USD"
    confidence: float = 0.0
    text: str = ""
    phash: str = ""
    transaction_id: str = ""
    receipt_kind: str = ""
    custom: dict[str, str] = field(default_factory=dict)
    language: str = "en"
    median_aov_minor: int = 10_000
    event_name: str = "Purchase"


@dataclass
class Decision:
    action: str
    confidence: float
    topic: str
    region_id: str
    custom: dict[str, str]
    event_name: str
    reason: str


@dataclass
class HumanApprovalSignal:
    workflow: str
    signal: str
    confidence: float
    region_id: str
    workspace_id: str
