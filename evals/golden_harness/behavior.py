"""Behavioral golden cases for the cascade, the ref token, and click-id case."""

from __future__ import annotations

import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SRC = ROOT / "services" / "ai-revenue-engine" / "src"
if str(SRC) not in sys.path:
    sys.path.insert(0, str(SRC))

from ai_revenue_engine.cascade import WorkspaceState, decide
from ai_revenue_engine.contracts import Signal
from ai_revenue_engine.firewall import phi_leaked
from ai_revenue_engine.vbo import score

CASES = Path(__file__).with_name("behavior_cases.json")
ALPHABET = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
EXACT = ("fbclid", "gclid", "gbraid", "wbraid", "ttclid")


def ref_token(seed: str) -> str:
    hash_value = 2166136261
    for char in seed:
        hash_value ^= ord(char)
        hash_value = (hash_value * 16777619) & 0xFFFFFFFF
    return "".join(ALPHABET[(hash_value >> (index * 5)) & 31] for index in range(4))


def parse_clicks(query: str) -> dict[str, str]:
    found: dict[str, str] = {}
    for part in query.split("&"):
        if "=" not in part:
            continue
        key, value = part.split("=", 1)
        if key in EXACT or key.startswith("utm_"):
            found[key] = value
    return found


def fallback_match(saved: dict[str, object], seen: dict[str, object]) -> bool:
    if seen.get("ref") and seen.get("ref") == saved.get("ref"):
        return True
    country = saved.get("country")
    device = saved.get("device")
    if not country or not device:
        return False
    if seen.get("country") != country or seen.get("device") != device:
        return False
    return abs(int(str(seen["at"])) - int(str(saved["at"]))) <= 180_000


def _text(raw: dict[str, object], key: str, default: str = "") -> str:
    value = raw.get(key, default)
    return default if value is None else str(value)


def _int(raw: dict[str, object], key: str, default: int) -> int:
    value = raw.get(key, default)
    if isinstance(value, bool) or not isinstance(value, (int, float)):
        return default
    return int(value)


def _float(raw: dict[str, object], key: str, default: float = 0.0) -> float:
    value = raw.get(key, default)
    if isinstance(value, bool) or not isinstance(value, (int, float)):
        return default
    return float(value)


def load_signal(raw: dict[str, object]) -> Signal:
    custom_raw = raw.get("custom", {})
    custom: dict[str, str] = {}
    if isinstance(custom_raw, dict):
        custom = {str(key): str(value) for key, value in custom_raw.items()}
    return Signal(
        kind=_text(raw, "kind"),
        source=_text(raw, "source"),
        region_id=_text(raw, "region_id"),
        workspace_id=_text(raw, "workspace_id"),
        order_id=_text(raw, "order_id"),
        amount_minor=_int(raw, "amount_minor", 0),
        currency=_text(raw, "currency", "USD"),
        confidence=_float(raw, "confidence"),
        text=_text(raw, "text"),
        phash=_text(raw, "phash"),
        transaction_id=_text(raw, "transaction_id"),
        receipt_kind=_text(raw, "receipt_kind"),
        custom=custom,
        language=_text(raw, "language", "en"),
        median_aov_minor=_int(raw, "median_aov_minor", 10_000),
        event_name=_text(raw, "event_name", "Purchase"),
    )


def run_behavior() -> dict[str, float]:
    payload = json.loads(CASES.read_text(encoding="utf-8"))
    cases = payload["cases"]
    if not isinstance(cases, list):
        raise TypeError("behavior cases")
    true_positive = 0
    false_positive = 0
    duplicate_dispatches = 0
    future_false = 0
    phi_leaks = 0
    for case in cases:
        if not isinstance(case, dict):
            raise TypeError("case")
        kind = str(case.get("type", "revenue"))
        if kind == "edge":
            _check_edge(case)
            continue
        if kind == "vbo":
            _check_vbo(case)
            continue
        state = WorkspaceState()
        prior = case.get("prior", [])
        if isinstance(prior, list):
            for item in prior:
                if isinstance(item, dict):
                    decide(load_signal(item), state)
        signal_raw = case.get("signal")
        if not isinstance(signal_raw, dict):
            raise TypeError("signal")
        decision = decide(load_signal(signal_raw), state)
        expect = str(case.get("expect_action"))
        if decision.action != expect:
            raise RuntimeError(f"{case.get('id')} got {decision.action} want {expect}")
        should = bool(case.get("should_dispatch"))
        dispatched = decision.action == "dispatch"
        if should and dispatched:
            true_positive += 1
        if not should and dispatched:
            false_positive += 1
        tags = case.get("tags", [])
        if isinstance(tags, list) and "duplicate" in tags and dispatched:
            duplicate_dispatches += 1
        if isinstance(tags, list) and "future" in tags and dispatched:
            future_false += 1
        if phi_leaked(decision.custom):
            phi_leaks += 1
    predicted = true_positive + false_positive
    precision = 1.0 if predicted == 0 else true_positive / predicted
    return {
        "cases": float(len(cases)),
        "precision": precision,
        "duplicate_dispatches": float(duplicate_dispatches),
        "future_intent_false_positives": float(future_false),
        "phi_leaks": float(phi_leaks),
    }


def _check_edge(case: dict[str, object]) -> None:
    op = str(case.get("op"))
    if op == "clicks":
        query = str(case.get("query", ""))
        expect = case.get("expect")
        if parse_clicks(query) != expect:
            raise RuntimeError(f"clicks {case.get('id')}")
        return
    if op == "ref":
        if ref_token(str(case.get("seed", ""))) != case.get("expect"):
            raise RuntimeError(f"ref {case.get('id')}")
        return
    if op == "fallback":
        saved = case.get("saved")
        seen = case.get("seen")
        if not isinstance(saved, dict) or not isinstance(seen, dict):
            raise TypeError("fallback")
        if fallback_match(saved, seen) is not case.get("expect"):
            raise RuntimeError(f"fallback {case.get('id')}")
        return
    raise RuntimeError(f"edge op {op}")


def _check_vbo(case: dict[str, object]) -> None:
    lead = score(_float(case, "p_sale"), _float(case, "aov"), _int(case, "age_min", 0))
    if case.get("expect_event") in ("", None):
        if lead is not None:
            raise RuntimeError(f"vbo {case.get('id')}")
        return
    if lead is None or lead.event_name != "QualifiedLead":
        raise RuntimeError(f"vbo {case.get('id')}")
    if lead.predicted_value != _float(case, "expect_value"):
        raise RuntimeError(f"vbo value {case.get('id')}")
