"""Tier 1 multilingual payment pre-filter."""

from __future__ import annotations

import re

FUTURE_PHRASES = (
    "i will pay next week",
    "how much is it?",
    "how much is it",
    "vou pagar semana que vem",
    "quanto custa",
    "cuánto cuesta",
    "cuanto cuesta",
    "سأدفع الأسبوع القادم",
    "بكم",
    "сколько стоит",
    "заплачу на следующей неделе",
    "канча турат",
    "кийинки жумада төлөйм",
)

TRIGGERS = (
    "paid",
    "payment",
    "paguei",
    "pagué",
    "pague",
    "pagado",
    "دفعت",
    "оплатил",
    "оплата",
    "төлөдүм",
    "төлөм",
)

_AMOUNT = re.compile(
    r"(?P<cur>R\$|\$|€|AED|SAR|USD|KGS|сом|руб|₸|ريال|درهم)"
    r"\s*(?P<num>\d+(?:[.,]\d+)?)|"
    r"(?P<num2>\d+(?:[.,]\d+)?)\s*"
    r"(?P<cur2>R\$|\$|€|AED|SAR|USD|KGS|сом|руб|₸|ريال|درهم)",
    re.IGNORECASE,
)


def is_future_intent(text: str) -> bool:
    folded = text.casefold()
    return any(phrase.casefold() in folded for phrase in FUTURE_PHRASES)


def is_payment_trigger(text: str) -> bool:
    folded = text.casefold()
    return any(trigger.casefold() in folded for trigger in TRIGGERS)


def amount_in_text(text: str) -> tuple[str, str] | None:
    match = _AMOUNT.search(text)
    if match is None:
        return None
    currency = match.group("cur") or match.group("cur2") or ""
    number = match.group("num") or match.group("num2") or ""
    return currency, number
