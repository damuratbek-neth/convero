"""Proactive QualifiedLead. This is not a rewrite of a stale Purchase."""

from __future__ import annotations

from dataclasses import dataclass


@dataclass(frozen=True)
class QualifiedLead:
    event_name: str
    predicted_value: float
    window_minutes: int


def predicted_value(p_sale: float, expected_aov: float) -> float:
    return p_sale * expected_aov


def score(p_sale: float, expected_aov: float, age_minutes: int) -> QualifiedLead | None:
    if age_minutes < 15 or age_minutes > 60:
        return None
    return QualifiedLead("QualifiedLead", predicted_value(p_sale, expected_aov), age_minutes)
