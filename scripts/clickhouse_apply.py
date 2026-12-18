"""Apply the ClickHouse analytics migration over HTTP."""

import os
import urllib.parse
import urllib.request
from pathlib import Path


def statements(text: str) -> list[str]:
    chunks: list[str] = []
    buf: list[str] = []
    for line in text.splitlines():
        stripped = line.strip()
        if not stripped or stripped.startswith("--"):
            continue
        buf.append(line)
        if stripped.endswith(";"):
            chunks.append("\n".join(buf).strip())
            buf = []
    if buf:
        raise SystemExit("unterminated clickhouse statement")
    return chunks


def http_call(url: str, body: bytes | None, user: str, password: str) -> bytes:
    parsed = urllib.parse.urlparse(url)
    if parsed.scheme != "http" or parsed.hostname is None or parsed.username is not None:
        raise SystemExit("clickhouse url must be http without userinfo")
    method = "POST" if body is not None else "GET"
    request = urllib.request.Request(url, data=body, method=method)
    request.add_header("X-ClickHouse-User", user)
    request.add_header("X-ClickHouse-Key", password)
    with urllib.request.urlopen(request, timeout=30) as response:  # nosec B310
        return response.read()


def main() -> None:
    root = Path(__file__).resolve().parents[1]
    user = os.environ["CH_USER"]
    password = os.environ["CH_PASSWORD"]
    endpoint = os.environ["CH_URL"].rstrip("/") + "/"
    for name in ("0001_analytics_schema.sql", "0002_trace_status.sql"):
        text = (root / "db/clickhouse/migrations" / name).read_text()
        for stmt in statements(text):
            http_call(endpoint, stmt.encode(), user, password)
    query = urllib.parse.urlencode(
        {
            "query": "SELECT count() FROM system.tables WHERE database = 'convero'",
        }
    )
    count = int(http_call(endpoint + "?" + query, None, user, password).strip())
    if count < 5:
        raise SystemExit(f"clickhouse tables {count}")
    columns = urllib.parse.urlencode(
        {
            "query": (
                "SELECT count() FROM system.columns "
                "WHERE database = 'convero' AND table = 'live_dollar_traces' "
                "AND name IN ('http_status', 'emq')"
            ),
        }
    )
    found = int(http_call(endpoint + "?" + columns, None, user, password).strip())
    if found != 2:
        raise SystemExit(f"live_dollar_traces columns {found}")
    print(f"clickhouse tables {count} trace columns {found}")


if __name__ == "__main__":
    main()
