"""Zero-click cascade. This process does not send WhatsApp, broadcasts, or cold outreach."""

from __future__ import annotations

from dataclasses import dataclass, field

from ai_revenue_engine.contracts import (
    REGIONS,
    TOPIC_DISPATCH,
    Decision,
    HumanApprovalSignal,
    Signal,
)
from ai_revenue_engine.firewall import phi_leaked, strip_phi
from ai_revenue_engine.prefilter import is_future_intent

TIER0 = frozenset({"stripe", "paypal", "mercadopago", "shopify", "tap", "xendit"})


def normalize_source(source: str) -> str:
    return source.casefold().replace(" ", "").replace("_", "")


@dataclass
class WorkspaceState:
    median_aov_minor: int = 10_000
    tier0_orders: set[str] = field(default_factory=set)
    phashes: set[str] = field(default_factory=set)
    transactions: set[str] = field(default_factory=set)
    log: list[str] = field(default_factory=list)
    approvals: list[HumanApprovalSignal] = field(default_factory=list)


def _in_band(amount: int, median: int) -> bool:
    if median <= 0 or amount <= 0:
        return False
    low = 0.15 * median
    high = 6.0 * median
    return low <= amount <= high


def decide(signal: Signal, state: WorkspaceState) -> Decision:
    custom = strip_phi(signal.custom)
    if signal.region_id not in REGIONS:
        state.log.append("missing region")
        return Decision("ignore", signal.confidence, "", signal.region_id, custom, signal.event_name, "region")
    if signal.text and is_future_intent(signal.text):
        state.log.append("future intent")
        return Decision("ignore", signal.confidence, "", signal.region_id, custom, signal.event_name, "future")
    source = normalize_source(signal.source)
    if signal.kind == "webhook" and source in TIER0:
        if signal.order_id and signal.order_id in state.tier0_orders:
            return Decision("suppress", 1.0, "", signal.region_id, custom, signal.event_name, "tier0-duplicate")
        if signal.order_id:
            state.tier0_orders.add(signal.order_id)
        return _dispatch(signal, state, custom, 1.0, "tier0")
    if signal.order_id and signal.order_id in state.tier0_orders:
        return Decision("suppress", signal.confidence, "", signal.region_id, custom, signal.event_name, "tier0-chat")
    if signal.phash and signal.phash in state.phashes:
        return Decision("suppress", signal.confidence, "", signal.region_id, custom, signal.event_name, "phash")
    if signal.transaction_id and signal.transaction_id in state.transactions:
        return Decision("suppress", signal.confidence, "", signal.region_id, custom, signal.event_name, "transaction")
    median = signal.median_aov_minor or state.median_aov_minor
    if signal.confidence >= 0.94 and _in_band(signal.amount_minor, median):
        return _dispatch(signal, state, custom, signal.confidence, "tier3")
    if 0.65 <= signal.confidence <= 0.93:
        state.approvals.append(
            HumanApprovalSignal(
                "HumanApprovalWorkflow",
                "human_approval",
                signal.confidence,
                signal.region_id,
                signal.workspace_id,
            )
        )
        return Decision("hitl", signal.confidence, "", signal.region_id, custom, signal.event_name, "hitl")
    if signal.confidence >= 0.94:
        state.log.append("aov")
        return Decision("block", signal.confidence, "", signal.region_id, custom, signal.event_name, "aov")
    state.log.append("below 0.65")
    return Decision("ignore", signal.confidence, "", signal.region_id, custom, signal.event_name, "low")


def _dispatch(signal: Signal, state: WorkspaceState, custom: dict[str, str], confidence: float, reason: str) -> Decision:
    if signal.phash:
        state.phashes.add(signal.phash)
    if signal.transaction_id:
        state.transactions.add(signal.transaction_id)
    if phi_leaked(custom):
        state.log.append("phi")
        return Decision("ignore", confidence, "", signal.region_id, {}, signal.event_name, "phi")
    return Decision("dispatch", confidence, TOPIC_DISPATCH, signal.region_id, custom, signal.event_name, reason)
