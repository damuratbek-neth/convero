"""Kafka consumer interface. Tests use an in-memory queue. No broker client."""

from __future__ import annotations

from typing import Protocol

from ai_revenue_engine.contracts import Envelope


class Consumer(Protocol):
    def poll(self) -> Envelope | None: ...


class MemoryConsumer:
    def __init__(self, items: list[Envelope]) -> None:
        self._items = list(items)

    def poll(self) -> Envelope | None:
        if not self._items:
            return None
        return self._items.pop(0)
