#!/usr/bin/env python3
"""Live receipt harness. A set under 200 does not report partner accuracy."""

from __future__ import annotations

import json
from dataclasses import dataclass
from pathlib import Path

MINIMUM = 200
PHI = ("diagnosis", "medication", "ssn", "dob", "mrn", "patient", "phi")


@dataclass
class Report:
    sample_count: int
    error_count: int
    partner_accuracy: None = None


def evaluate(samples: list[dict[str, object]]) -> Report:
    errors = 0
    seen: set[str] = set()
    for sample in samples:
        custom = sample.get("custom")
        if isinstance(custom, dict):
            for key in custom:
                if str(key).casefold() in PHI or str(key).casefold().startswith("phi_"):
                    errors += 1
                    break
        digest = str(sample.get("phash") or "")
        dispatched = bool(sample.get("dispatched"))
        if digest and dispatched:
            if digest in seen:
                errors += 1
            seen.add(digest)
    return Report(sample_count=len(samples), error_count=errors)


def render(report: Report, *, live: bool) -> str:
    lines = [f"sample_count {report.sample_count}", f"error_count {report.error_count}"]
    if not live or report.sample_count < MINIMUM:
        lines.append("each event is reconciled with you")
        return "\n".join(lines)
    lines.append("synthetic harness; not partner receipt accuracy")
    return "\n".join(lines)


def run(path: Path, *, live: bool = False) -> tuple[int, str]:
    samples = json.loads(path.read_text())
    if not isinstance(samples, list):
        raise SystemExit("samples")
    typed = [item for item in samples if isinstance(item, dict)]
    report = evaluate(typed)
    text = render(report, live=live and len(typed) >= MINIMUM)
    if len(typed) < MINIMUM:
        return 2, text
    if report.error_count:
        return 1, text
    if "sample_count" not in text or "error_count" not in text:
        return 1, text
    return 0, text


def main() -> None:
    root = Path(__file__).resolve().parent
    manifest = root / "manifest.json"
    if not manifest.exists():
        print("each event is reconciled with you")
        print("sample_count 0")
        print("error_count 0")
        raise SystemExit(2)
    code, text = run(manifest, live=False)
    print(text)
    raise SystemExit(code)


if __name__ == "__main__":
    main()
