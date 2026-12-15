#!/usr/bin/env bash
# Deprecated compatibility entry point. Use scripts/ops/backup.sh.
set -euo pipefail

echo "DEPRECATED: scripts/backup.sh moved to scripts/ops/backup.sh; update your invocation." >&2
exec "$(dirname "$0")/ops/backup.sh" "$@"
