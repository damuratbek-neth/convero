#!/usr/bin/env python3
"""Fail when a golden invariant path drifts from the validator JSON."""

from __future__ import annotations

import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
CASES = Path(__file__).with_name("cases.json")
VALIDATOR = ROOT / "contracts" / "validators" / "meta_v27.json"
sys.path.insert(0, str(Path(__file__).resolve().parent))
from behavior import run_behavior


def lookup(document: object, path: str) -> object:
    current = document
    for part in path.split("."):
        if not isinstance(current, dict) or part not in current:
            raise KeyError(path)
        current = current[part]
    return current


def main() -> None:
    spec = json.loads(VALIDATOR.read_text(encoding="utf-8"))
    payload = json.loads(CASES.read_text(encoding="utf-8"))
    cases = payload["cases"]
    if not isinstance(cases, list) or not cases:
        print("golden harness has no cases", file=sys.stderr)
        raise SystemExit(1)
    for case in cases:
        if not isinstance(case, dict):
            print("case shape", file=sys.stderr)
            raise SystemExit(1)
        path = case["path"]
        if not isinstance(path, str):
            print("case path", file=sys.stderr)
            raise SystemExit(1)
        try:
            actual = lookup(spec, path)
        except KeyError:
            print(f"missing {path}", file=sys.stderr)
            raise SystemExit(1) from None
        if actual != case["expect"]:
            print(f"drift {path}: {actual!r}", file=sys.stderr)
            raise SystemExit(1)
    stats = run_behavior()
    total = len(cases) + int(stats["cases"])
    if total <= 22:
        print("golden harness did not grow", file=sys.stderr)
        raise SystemExit(1)
    if stats["precision"] < 0.985:
        print(f"precision {stats['precision']}", file=sys.stderr)
        raise SystemExit(1)
    if stats["duplicate_dispatches"] != 0 or stats["future_intent_false_positives"] != 0 or stats["phi_leaks"] != 0:
        print(stats, file=sys.stderr)
        raise SystemExit(1)
    print(f"golden harness ok ({total} cases)")


if __name__ == "__main__":
    main()
