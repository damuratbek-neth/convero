"""Speed-to-lead and unanswered high-intent loss. No outbound messages."""

from __future__ import annotations

from dataclasses import dataclass

from ai_revenue_engine.prefilter import is_future_intent, is_payment_trigger


@dataclass(frozen=True)
class Leakage:
    replies_per_rep_hour: float
    unanswered_over_15: int
    lost_usd: float


def speed_to_lead(replies: int, hours: float) -> float:
    if hours <= 0:
        return 0.0
    return replies / hours


def unanswered_high_intent(text: str, wait_minutes: float, answered: bool) -> bool:
    if answered or wait_minutes <= 15:
        return False
    return is_payment_trigger(text) and not is_future_intent(text)


def estimate(replies: int, hours: float, unanswered: int, aov_usd: float) -> Leakage:
    return Leakage(speed_to_lead(replies, hours), unanswered, unanswered * aov_usd)
