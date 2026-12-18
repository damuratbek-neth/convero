#!/usr/bin/env python3
"""Cell offer check. Does not boot a cloud and does not claim a live second cell."""

from __future__ import annotations

import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def main() -> None:
    offer = json.loads((ROOT / "infra/cells/offer.json").read_text())
    if offer["first_ten_offer"] != ["us-east"]:
        raise SystemExit("first ten offer must stay us-east")
    if offer["sold_residency"] is not False:
        raise SystemExit("residency is not sold to the first ten")
    built = set(offer["built"])
    if built != {"us-east", "eu-central", "me-central"}:
        raise SystemExit(f"built cells {built}")
    us = (ROOT / "infra/opentofu/cells/us-east/main.tf").read_text()
    eu = (ROOT / "infra/opentofu/cells/eu-central/main.tf").read_text()
    me = (ROOT / "infra/opentofu/cells/me-central/main.tf").read_text()
    if 'first_ten_offer = true' not in us:
        raise SystemExit("us-east is the first-ten cell")
    if "first_ten_offer = true" in eu or "first_ten_offer = true" in me:
        raise SystemExit("second cells are outside the first-ten offer")
    module = (ROOT / "infra/opentofu/modules/cell/main.tf").read_text()
    if "resource " in module:
        raise SystemExit("the cell module must not create cloud resources")
    guard = (ROOT / "services/core-platform/internal/prodguard/guard.go").read_text()
    if "fixture X-Ray, fixture MCP, and sandbox billing are disabled in production" not in guard:
        raise SystemExit("production block text changed")
    schema = (ROOT / "db/postgres/migrations/0001_init_schema.sql").read_text()
    if "app.enforce_workspace_region" not in schema:
        raise SystemExit("region trigger missing")
    print("cell offer check passed")


if __name__ == "__main__":
    main()
