#!/usr/bin/env python3
"""Checks the Mode B stand contract without starting Docker."""

from __future__ import annotations

from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def main() -> None:
    compose = (ROOT / "docker-compose.yml").read_text()
    demo = (ROOT / "docker-compose.demo.yml").read_text()
    simulate = (ROOT / "scripts" / "demo-simulate.py").read_text()
    if '--appendonly", "yes"' not in compose and "--appendonly yes" not in compose:
        raise SystemExit("valkey appendonly is not set")
    if "convero_login" not in demo:
        raise SystemExit("stand database url must use convero_login")
    if demo.count("APP_ENV: development") < 2:
        raise SystemExit("stand app env must stay development")
    if "APP_ENV: production" in demo:
        raise SystemExit("the stand compose must not boot production")
    if "CAPI HTTP 200" not in simulate:
        raise SystemExit("demo script lost the capi check")
    if "approve" not in simulate:
        raise SystemExit("demo script lost the human approve")
    print("stand contract check passed")


if __name__ == "__main__":
    main()
