#!/usr/bin/env bash
# Dev mode: run the backend (:8787) + traffic proxy (:8788) together with the frontend next dev (:5173).
# The frontend reverse-proxies /api to the backend; Ctrl-C exits everything.
#
# For the single-binary mode (frontend embedded), see the "Single binary" section of the README; it does not use this script.
set -euo pipefail
cd "$(dirname "$0")"

# Preflight. Without these the backend refuses to start, and says so in a few
# log lines after the frontend is already up: name what is missing instead.
missing=0
need() { printf '[dev] %s\n' "$1" >&2; missing=1; }
fix() { printf '       %s\n' "$1" >&2; }
for tool in go npm; do
  command -v "$tool" >/dev/null 2>&1 || need "$tool is not installed"
done
# The sources config.PostgresDSN reads, in its order: ARTEX_PG_DSN, the
# ARTEX_PG_* parts, then the database section of config.json.
config_file="${ARTEX_CONFIG:-$PWD/config.json}"
if [ -z "${ARTEX_PG_DSN:-}${ARTEX_PG_HOST:-}${ARTEX_PG_PORT:-}${ARTEX_PG_USER:-}${ARTEX_PG_PASSWORD:-}${ARTEX_PG_DBNAME:-}${ARTEX_PG_SSLMODE:-}" ] \
  && ! grep -Eq '"(dsn|host)"' "$config_file" 2>/dev/null; then
  need "no PostgreSQL is configured"
  fix "start the compose database and point the backend at it:"
  fix "docker compose -f docker-compose.yml -f docker-compose.dev.yml up -d postgres"
  fix "export ARTEX_PG_HOST=127.0.0.1 ARTEX_PG_PORT=5432 ARTEX_PG_USER=artex ARTEX_PG_DBNAME=artex ARTEX_PG_PASSWORD=<POSTGRES_PASSWORD from .env>"
  fix "or copy config.example.json to config.json and fill in its database section"
fi
# Agent isolation needs Linux and root (server/isolation.go); anywhere else the
# start is fail-closed until the development opt-out is set.
case "${ARTEX_ALLOW_UNISOLATED:-}" in
  1|[tT]|[tT][rR][uU][eE]) ;;
  *)
    if [ "$(uname -s)" != "Linux" ] || [ "$(id -u)" -ne 0 ]; then
      need "this host cannot isolate agent processes ($(uname -s), uid $(id -u)): the backend will not start"
      fix "export ARTEX_ALLOW_UNISOLATED=1   # development only: agents run as you and can read the keys, config and database credentials"
      fix "or use the Docker dev stack: docker compose -f docker-compose.yml -f docker-compose.dev.yml up -d --build artex web-dev"
    fi
    ;;
esac
[ "$missing" -eq 0 ] || exit 1

# On exit, kill all child processes in this process group (backend + frontend).
cleanup() { kill 0 2>/dev/null || true; }
trap cleanup EXIT INT TERM

# Backend (plain go run, frontend not embedded); the concurrent work agent count is configured under "System Settings".
# Agent isolation needs Linux and root: anywhere else ARTEX_ALLOW_UNISOLATED=1 opts into the degraded
# development mode, which the backend logs in a banner and shows in the web UI (agents run as you and
# can read the keys, config and database credentials). For real isolation use the Docker dev stack
# (docker-compose.dev.yml). As root, a failed isolation self-test stops the start (server/isolation.go).
go run ./cmd/artex -addr :8787 -proxy 127.0.0.1:8788 &

# Frontend hot reload (Vite/Next dev server, /api reverse-proxied to :8787).
( cd web && npm run dev ) &

echo "[dev] backend :8787 / proxy :8788 / frontend http://localhost:5173  (Ctrl-C to exit)"
wait
