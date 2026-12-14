#!/bin/sh
# Docker dev entrypoint for the artex service (docker-compose.dev.yml).
#
# Default mode: build ./cmd/artex and restart it whenever a .go file under /src
# changes. The change detection is a two-second mtime poll (find -newer): no
# third-party watcher and no extra image dependency, matching the restricted-
# network constraints the build stage already targets.
#
# ARTEX_DEV_DEBUG=1 instead starts the freshly built binary under a headless
# delve (--accept-multiclient) listening on :2345 so an IDE can attach with
# "Attach to remote process". delve runs one process lifetime: restart the
# container (docker compose -f ... up -d --force-recreate artex) to re-arm
# breakpoints after the program exits.
#
# Same as dev.sh, the binary is built WITHOUT the embedui tag: the panel on
# :8787 serves only the API, the frontend comes from the web-dev service.
#
# The binary lives at /app/artex-dev on purpose: config.BaseDir() is the binary's
# directory, so /app reproduces the deploy image's layout exactly — data dir
# /app/data (the ./data bind mount the runner and workers share) and skill dir
# /app/skills (the ./skills bind mount). Building it to /out instead would put
# the panel's runtime state in /out/data, out of the runner's reach.
set -u
cd /src || exit 1
mkdir -p /app

# Docker Desktop for Windows presents bind mounts as 0777, which fails the
# agent-isolation self-test ("skill entry ... writable by others", "Bash can
# create files in /app/data") and starts the panel degraded. chmod DOES take
# effect in the container's view on current Docker Desktop, so repair the
# roots the self-test checks: the data root and the checkout must not be
# group/other-writable for the executor probe, and no skills entry may be
# writable by others. On a Linux host these lines are no-ops (the modes are
# already tighter), and /app/keys stays 0700 as the image creates it.
chmod 0755 /app/data /app/keys /src 2>/dev/null || true
chmod -R go-w /app/skills 2>/dev/null || true

BIN=/app/artex-dev
ARGS="-addr :8787 -proxy :8788"

build() {
    if [ "${ARTEX_DEV_DEBUG:-0}" = "1" ]; then
        # -N -l disable optimizations and inlining so delve sees every variable
        # and step the source shows; without the embedui tag the API-only
        # binary needs no frontend assets.
        go build -buildvcs=false -gcflags="all=-N -l" -o "$BIN" ./cmd/artex
    else
        # -buildvcs=false: the container user (root) may not match the checkout
        # owner, and git then refuses VCS stamping ("dubious ownership") and
        # fails the build; the dev binary carries no VCS stamp anyway.
        go build -buildvcs=false -o "$BIN" ./cmd/artex
    fi
}

if [ "${ARTEX_DEV_DEBUG:-0}" = "1" ]; then
    build
    exec dlv exec --headless --listen=:2345 --api-version=2 \
        --accept-multiclient --continue "$BIN" -- $ARGS
fi

build
"$BIN" $ARGS &
pid=$!
# docker stop signals PID 1 (this script) only; forward it to artex so a task
# is not cut off mid-flight by the 10-second SIGKILL grace period.
trap 'kill -TERM "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true' INT TERM

stamp=/app/.dev-stamp
touch "$stamp"
while :; do
    sleep 2
    changed=$(find /src -name '*.go' -newer "$stamp" -print -quit 2>/dev/null)
    [ -z "$changed" ] && continue
    echo "[dev] change in $changed, rebuilding..."
    touch "$stamp"
    if build; then
        kill -TERM "$pid" 2>/dev/null || true
        wait "$pid" 2>/dev/null || true
        "$BIN" $ARGS &
        pid=$!
        echo "[dev] backend restarted"
    else
        # A broken worktree must not take the running panel down: keep the old
        # process until the source compiles again.
        echo "[dev] build failed; keeping the running binary" >&2
    fi
done
