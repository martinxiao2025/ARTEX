#!/usr/bin/env bash
# Deprecated compatibility entry point. Use scripts/ops/rotate-secrets.sh.
set -euo pipefail

echo "DEPRECATED: scripts/rotate-secrets.sh moved to scripts/ops/rotate-secrets.sh; update your invocation." >&2
exec "$(dirname "$0")/ops/rotate-secrets.sh" "$@"
