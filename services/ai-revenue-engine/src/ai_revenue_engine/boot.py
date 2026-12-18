"""Production startup checks for the revenue engine."""

from __future__ import annotations

import os


def production_block() -> str:
    if os.environ.get("APP_ENV") != "production":
        return ""
    mode = os.environ.get("AI_PROVIDER_MODE", "mock")
    if mode in {"", "mock"}:
        return "mock graph and mock models are disabled in production"
    return ""
