#!/usr/bin/env python3
"""Fail when product copy in the web app uses prohibited phrases."""

from __future__ import annotations

import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
DENY = (
    "bulk messaging",
    "mass broadcast",
    "blast sender",
    "auto-dm",
    "cold outreach",
    "engagement booster",
)
SKIP = {"node_modules", ".next", "playwright-report", "test-results"}
SUFFIXES = {".ts", ".tsx", ".js", ".css", ".md", ".json", ".webmanifest", ".svg", ".html"}


def main() -> None:
    failed = False
    root = ROOT / "apps" / "web-app"
    for path in root.rglob("*"):
        if not path.is_file() or path.suffix not in SUFFIXES:
            continue
        if set(path.parts) & SKIP:
            continue
        text = path.read_text(encoding="utf-8", errors="replace").lower()
        for phrase in DENY:
            if phrase in text:
                print(f"{path} contains prohibited copy", file=sys.stderr)
                failed = True
    if failed:
        raise SystemExit(1)
    print("aup lint ok")


if __name__ == "__main__":
    main()
