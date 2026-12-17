"""Receipt labels. Classification is deterministic and does not call a vision API."""

from __future__ import annotations

import hashlib
import json
from dataclasses import dataclass


def classify_receipt(text: str) -> str:
    folded = text.casefold()
    if "pix" in folded:
        return "pix"
    if "kaspi" in folded:
        return "kaspi"
    if "swift" in folded:
        return "swift"
    if "stripe" in folded:
        return "stripe"
    if "sar" in folded or "ksa" in folded or "riyadh" in folded:
        return "ksa"
    if "aed" in folded or "dubai" in folded or "uae" in folded:
        return "uae"
    return ""


def average_hash(data: bytes, size: int = 8) -> str:
    if not data:
        return "0" * size
    step = max(len(data) // size, 1)
    samples = [data[min(i * step, len(data) - 1)] for i in range(size)]
    average = sum(samples) / len(samples)
    return "".join("1" if sample >= average else "0" for sample in samples)


@dataclass
class ContextCache:
    hits: int = 0
    _store: dict[str, str] | None = None

    def __post_init__(self) -> None:
        if self._store is None:
            self._store = {}

    def get(self, key: str) -> str | None:
        store = self._store or {}
        if key in store:
            self.hits += 1
            return store[key]
        return None

    def put(self, key: str, value: str) -> None:
        store = self._store or {}
        store[key] = value
        self._store = store


def extract_json(raw: str, cache: ContextCache) -> dict[str, object]:
    key = hashlib.sha256(raw.encode("utf-8")).hexdigest()
    cached = cache.get(key)
    if cached is not None:
        loaded = json.loads(cached)
        if not isinstance(loaded, dict):
            raise TypeError("extraction")
        return loaded
    loaded = json.loads(raw)
    if not isinstance(loaded, dict):
        raise TypeError("extraction")
    cache.put(key, raw)
    return loaded
