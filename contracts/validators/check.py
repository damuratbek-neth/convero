#!/usr/bin/env python3
"""Check Meta v27.0 invariants against topics and migrations."""

from __future__ import annotations

import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
VALIDATOR = Path(__file__).with_name("meta_v27.json")
TOPICS = ROOT / "infra" / "redpanda" / "topics.json"
PROTO = ROOT / "contracts" / "proto" / "v1" / "common.proto"
POSTGRES = ROOT / "db" / "postgres" / "migrations" / "0001_init_schema.sql"
CLICKHOUSE = ROOT / "db" / "clickhouse" / "migrations" / "0001_analytics_schema.sql"

HASH_FIELDS = {
    "ph",
    "em",
    "fn",
    "ln",
    "ct",
    "st",
    "zp",
    "country",
    "ge",
    "db",
}
NEVER_HASH = {
    "ctwa_clid",
    "fbp",
    "fbc",
    "client_ip_address",
    "client_user_agent",
    "ig_sid",
    "page_scoped_user_id",
}
TOPIC_SPEC = {
    "meta.webhooks.raw": ("phone_number_id", 30, 2_592_000_000),
    "coexistence.history.sync": ("workspace_id", 14, 1_209_600_000),
    "web.bridge.events": ("session_hash", 14, 1_209_600_000),
    "revenue.signals.detected": ("workspace_id", 30, 2_592_000_000),
    "capi.dispatch.queue": ("dataset_id", 7, 604_800_000),
    "capi.dispatch.dlq": ("dataset_id", 14, 1_209_600_000),
}
POSTGRES_TABLES = (
    "workspaces",
    "meta_connections",
    "ad_snapshots",
    "identity_graph",
    "pii_vault",
    "conversations",
    "revenue_events",
    "capi_idempotency_ledger",
    "paddle_subscriptions",
    "audit_logs",
    "data_deletion_requests",
)
CLICKHOUSE_TABLES = (
    "ad_spend_hourly",
    "messaging_events",
    "attributed_revenue",
    "sales_leakage_metrics",
    "live_dollar_traces",
)
MARKER = "TO" + "DO"


def fail(message: str) -> None:
    print(message, file=sys.stderr)
    raise SystemExit(1)


def load(path: Path) -> dict[str, object]:
    data = json.loads(path.read_text(encoding="utf-8"))
    if not isinstance(data, dict):
        fail(f"{path} must be an object")
    return data


def main() -> None:
    spec = load(VALIDATOR)
    topics_doc = load(TOPICS)
    proto = PROTO.read_text(encoding="utf-8")
    postgres = POSTGRES.read_text(encoding="utf-8")
    clickhouse = CLICKHOUSE.read_text(encoding="utf-8")

    if spec["meta_graph_version"] != "v27.0":
        fail("meta_graph_version")
    if spec["regions"] != ["us-east", "eu-central", "me-central"]:
        fail("regions")

    coexistence = spec["coexistence"]
    if not isinstance(coexistence, dict):
        fail("coexistence")
    if coexistence.get("skip_phone_registration") is not True:
        fail("skip_phone_registration")
    probe = coexistence["probe"]
    if not isinstance(probe, dict):
        fail("probe")
    if probe.get("method") != "GET" or probe.get("path") != "/v27.0/{PHONE_ID}":
        fail("probe path")
    if probe.get("fields") != ["is_on_biz_app", "platform_type"]:
        fail("probe fields")
    expect = probe["expect"]
    if not isinstance(expect, dict):
        fail("probe expect")
    if expect.get("is_on_biz_app") is not True or expect.get("platform_type") != "CLOUD_API":
        fail("probe expect values")
    if coexistence.get("sequence") != ["smb_app_state_sync", "history"]:
        fail("coexistence sequence")
    if coexistence.get("history_deadline_hours") != 24 or coexistence.get("history_once") is not True:
        fail("history window")
    if coexistence.get("error_2593109") != "Live 7-Day Audit":
        fail("error 2593109")
    if coexistence.get("media_history_days") != 14:
        fail("media history")

    emq = spec["emq"]
    if not isinstance(emq, dict) or emq.get("minimum_score") != 9.0:
        fail("emq score")
    hash_fields = emq["hash_fields"]
    if not isinstance(hash_fields, dict) or set(hash_fields) != HASH_FIELDS:
        fail("hash fields")
    never_hash = emq["never_hash"]
    if not isinstance(never_hash, list) or set(never_hash) != NEVER_HASH:
        fail("never hash")
    if set(hash_fields) & set(never_hash):
        fail("hash and never-hash overlap")

    fallback = spec["status_ads_fallback"]
    if not isinstance(fallback, dict):
        fail("status ads")
    if fallback.get("minimum_fields") != [
        "page_id",
        "whatsapp_business_account_id",
        "ph_sha256",
    ]:
        fail("status ads minimum")
    if fallback.get("external_id_alone_sufficient") is not False:
        fail("external_id")

    dedup = spec["dedup"]
    if not isinstance(dedup, dict):
        fail("dedup")
    if dedup.get("web_capi_shared_event_id_hours") != 48:
        fail("web dedup window")
    if dedup.get("messaging_capi_auto_dedup") is not False:
        fail("messaging auto dedup")
    if dedup.get("messaging_ledger") != "capi_idempotency_ledger":
        fail("ledger name")
    if dedup.get("messaging_reject_older_than_days") != 7:
        fail("stale reject")
    if dedup.get("stale_purchase_disposition") != "dropped_stale":
        fail("dropped_stale")
    if dedup.get("stale_purchase_becomes_qualified_lead") is not False:
        fail("stale purchase rewrite")
    if dedup.get("long_cycle_event") != "QualifiedLead":
        fail("QualifiedLead")
    dropped = (ROOT / "db" / "postgres" / "migrations" / "0002_capi_dropped_stale.sql").read_text(encoding="utf-8")
    if "dropped_stale" not in dropped:
        fail("0002 dropped_stale")

    firewall = spec["telemetry_firewall"]
    if not isinstance(firewall, dict):
        fail("firewall")
    if firewall.get("flag") != "health_safe" or firewall.get("strips_phi_from_capi_custom_params") is not True:
        fail("health-safe flag")

    deletion = spec["data_deletion"]
    if not isinstance(deletion, dict):
        fail("deletion")
    if deletion.get("algorithm") != "HMAC-SHA256" or deletion.get("signed_request") is not True:
        fail("signed_request")
    if deletion.get("kms_shred") is not True:
        fail("kms shred")
    if deletion.get("response_fields") != ["url", "confirmation_code"]:
        fail("deletion response")

    if spec.get("identity_graph_click_ids") != ["gclid", "gbraid", "wbraid", "ttclid"]:
        fail("click ids")

    topics = topics_doc["topics"]
    if not isinstance(topics, list) or len(topics) != len(TOPIC_SPEC):
        fail("topic count")
    seen: set[str] = set()
    for topic in topics:
        if not isinstance(topic, dict):
            fail("topic shape")
        name = topic["name"]
        if not isinstance(name, str) or name not in TOPIC_SPEC:
            fail(f"unknown topic {name}")
        key, days, millis = TOPIC_SPEC[name]
        if topic.get("key") != key or topic.get("retention_days") != days:
            fail(f"retention {name}")
        if topic.get("retention_ms") != millis or days * 24 * 60 * 60 * 1000 != millis:
            fail(f"retention ms {name}")
        if name not in proto:
            fail(f"proto missing {name}")
        seen.add(name)
    if seen != set(TOPIC_SPEC):
        fail("topic set")

    for table in POSTGRES_TABLES:
        if f"CREATE TABLE IF NOT EXISTS {table}" not in postgres:
            fail(f"postgres table {table}")
        if "region_id region_id NOT NULL" not in postgres:
            fail("region_id column")
    if postgres.count("ENABLE ROW LEVEL SECURITY") != len(POSTGRES_TABLES):
        fail("rls count")
    if postgres.count("FORCE ROW LEVEL SECURITY") != len(POSTGRES_TABLES):
        fail("force rls count")
    sprint4 = (ROOT / "db/postgres/migrations/0003_product_surface.sql").read_text(encoding="utf-8")
    sprint4_tables = (
        "auth_sessions",
        "paddle_webhook_events",
        "custom_domains",
        "mcp_oauth_clients",
    )
    for table in sprint4_tables:
        if f"CREATE TABLE IF NOT EXISTS {table}" not in sprint4:
            fail(f"0003 table {table}")
    if sprint4.count("region_id region_id NOT NULL") < len(sprint4_tables):
        fail("0003 region")
    if sprint4.count("ENABLE ROW LEVEL SECURITY") != len(sprint4_tables):
        fail("0003 rls")
    if sprint4.count("FORCE ROW LEVEL SECURITY") != len(sprint4_tables):
        fail("0003 force rls")
    down3 = (ROOT / "db/postgres/migrations/0003_product_surface.down.sql").read_text(encoding="utf-8")
    for table in sprint4_tables:
        if table not in down3:
            fail(f"0003 down {table}")

    for click_id in ("gclid", "gbraid", "wbraid", "ttclid"):
        if click_id not in postgres:
            fail(f"identity column {click_id}")

    for table in CLICKHOUSE_TABLES:
        if f"convero.{table}" not in clickhouse:
            fail(f"clickhouse table {table}")
        if "ENGINE = MergeTree" not in clickhouse:
            fail("merge tree")
    if clickhouse.count("PARTITION BY (region_id, toYYYYMM(event_date))") != len(CLICKHOUSE_TABLES):
        fail("clickhouse partitions")

    scanned = (
        ROOT / "contracts",
        ROOT / "db",
        ROOT / "infra",
        ROOT / "docker-compose.yml",
        ROOT / "Makefile",
    )
    for path in scanned:
        files = [path] if path.is_file() else path.rglob("*")
        for file in files:
            if not file.is_file():
                continue
            text = file.read_text(encoding="utf-8", errors="replace")
            if MARKER in text:
                fail(f"unfinished marker in {file}")

    print("validators ok")


if __name__ == "__main__":
    main()
