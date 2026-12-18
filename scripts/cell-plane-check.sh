#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
if [ "${SKIP_CLICKHOUSE:-0}" = "1" ]; then
  echo "SKIP_CLICKHOUSE is not allowed on the cell path" >&2
  exit 1
fi
CELL_PLANE=1 scripts/data-plane-check.sh
