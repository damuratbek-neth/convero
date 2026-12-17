#!/usr/bin/env python3
"""Reject forbidden licenses in language manifests.

Infrastructure images named by the genesis brief are outside this scan.
See docs/licenses/dependency-policy.md.
"""

from __future__ import annotations

import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
ALLOW = {
    "MIT",
    "Apache-2.0",
    "BSD-2-Clause",
    "BSD-3-Clause",
    "ISC",
    "MPL-2.0",
}
DENY_TOKENS = ("GPL", "AGPL", "BUSL", "SSPL")
MANIFESTS = (
    "Cargo.toml",
    "go.mod",
    "package.json",
    "pyproject.toml",
)


def fail(message: str) -> None:
    print(message, file=sys.stderr)
    raise SystemExit(1)


def licenses_in_package_json(path: Path) -> list[str]:
    data = json.loads(path.read_text(encoding="utf-8"))
    if not isinstance(data, dict):
        fail(f"{path} is not an object")
    found: list[str] = []
    license_field = data.get("license")
    if isinstance(license_field, str):
        found.append(license_field)
    return found


def licenses_in_text(path: Path) -> list[str]:
    found: list[str] = []
    for line in path.read_text(encoding="utf-8").splitlines():
        stripped = line.strip()
        if stripped.startswith("license") and "=" in stripped:
            value = stripped.split("=", 1)[1].strip().strip('"').strip("'")
            if value:
                found.append(value)
    return found


def main() -> None:
    checked = 0
    for path in ROOT.rglob("*"):
        if not path.is_file():
            continue
        parts = set(path.parts)
        if parts & {".git", "node_modules", "target", ".next"}:
            continue
        if "contracts" in parts and "gen" in parts:
            continue
        if path.name not in MANIFESTS:
            continue
        if path.name == "package.json":
            declared = licenses_in_package_json(path)
        elif path.name == "go.mod":
            declared = []
        else:
            declared = licenses_in_text(path)
        text = path.read_text(encoding="utf-8")
        for token in DENY_TOKENS:
            if token in text:
                fail(f"{path} contains forbidden license token {token}")
        for license_name in declared:
            if license_name not in ALLOW:
                fail(f"{path} license {license_name} is outside the allow list")
        checked += 1
    if checked == 0:
        fail("no manifests scanned")
    print(f"license check ok ({checked} manifests)")


if __name__ == "__main__":
    main()
