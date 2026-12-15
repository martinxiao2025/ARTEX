#!/usr/bin/env bash
# Verify ARTEX locally: the checks a change has to pass before it is committed.
#
# Usage:
#   scripts/verify.sh [--full] [--security] [--go-only] [--web-only] [--keep-going]
#
#   --full       add selected Go race tests, Biome and the web static build
#   --security   run `govulncheck ./...` (requires govulncheck in PATH)
#   --go-only    run only the Go checks
#   --web-only   run only the web checks
#   --keep-going continue after a failed step and report every failure at the end
#   -h, --help   show this help
#
# The default checks gofmt, Go modules, build, vet, tests, web type-check and web
# unit tests, shellcheck and the shell/python checks. It does not need Docker.
#
# Prerequisites: go, node/npm and a Python 3 interpreter (python3 or python). A
# step whose optional tool is missing (shellcheck, zip), or whose platform cannot
# run it (the docker socket tests need AF_UNIX), is skipped with a note.
set -euo pipefail
cd "$(dirname "$0")/.."

usage() { sed -n '2,19p' scripts/verify.sh | sed 's/^# \?//'; }

FULL=0
SECURITY=0
GO_ONLY=0
WEB_ONLY=0
KEEP_GOING=0
while [ $# -gt 0 ]; do
  case "$1" in
    --full) FULL=1; shift ;;
    --security) SECURITY=1; shift ;;
    --go-only) GO_ONLY=1; shift ;;
    --web-only) WEB_ONLY=1; shift ;;
    --keep-going) KEEP_GOING=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "unknown option: $1" >&2; usage >&2; exit 2 ;;
  esac
done
if [ "$GO_ONLY" -eq 1 ] && [ "$WEB_ONLY" -eq 1 ]; then
  echo "--go-only and --web-only are mutually exclusive" >&2
  exit 2
fi
if [ "$SECURITY" -eq 1 ] && [ "$WEB_ONLY" -eq 1 ]; then
  echo "--security requires the Go checks and cannot be combined with --web-only" >&2
  exit 2
fi

FAILED_STEPS=()
run_step() {
  local label="$1" status
  shift
  printf '\n==> %s\n' "$label"
  if "$@"; then
    return 0
  else
    status=$?
  fi
  printf 'FAILED: %s (exit %d)\n' "$label" "$status" >&2
  if [ "$KEEP_GOING" -eq 0 ]; then
    exit 1
  fi
  # Keep just the step name and status. Arguments and output may be sensitive.
  FAILED_STEPS+=("$label (exit $status)")
  return 0
}

require_cmd() {
  if ! command -v "$1" >/dev/null 2>&1; then
    printf 'missing prerequisite: %s\n' "$1" >&2
    exit 127
  fi
}

# --go-only and --web-only narrow the run; otherwise both halves are checked.
want_go() { [ "$WEB_ONLY" -eq 0 ]; }
want_web() { [ "$GO_ONLY" -eq 0 ]; }

if want_go; then
  require_cmd go
  require_cmd git

  want=$(awk '/^go /{print $2; exit}' go.mod)
  got=$(go env GOVERSION | sed 's/^go//')
  # Numeric compare, portable to macOS (no GNU `sort -V`). A newer toolchain is fine.
  version_ge() {
    awk -v a="$1" -v b="$2" 'BEGIN {
      split(a, A, "."); split(b, B, ".")
      for (i = 1; i <= 3; i++) {
        if (A[i] + 0 > B[i] + 0) exit 0
        if (A[i] + 0 < B[i] + 0) exit 1
      }
      exit 0
    }'
  }
  if [ -z "$want" ] || [ -z "$got" ] || ! version_ge "$got" "$want"; then
    printf 'Go %s does not meet the go.mod floor %s\n' "$got" "$want" >&2
    exit 1
  fi

  if [ -z "${ARTEX_PG_DSN:-}" ]; then
    printf 'note: ARTEX_PG_DSN is unset; PostgreSQL-dependent tests will skip themselves\n'
  fi

  check_gofmt() {
    local out
    # Batch tracked paths for Git Bash's command-line limit. run_step calls
    # this function in an if, so propagate git and gofmt errors explicitly.
    out=$(git ls-files -z -- '*.go' | xargs -0 -n 100 gofmt -l) || return "$?"
    if [ -n "$out" ]; then
      printf 'gofmt required:\n%s\n' "$out"
      return 1
    fi
  }

  run_step "gofmt" check_gofmt
  run_step "go mod tidy -diff" go mod tidy -diff
  run_step "go mod verify" go mod verify
  run_step "go build" go build ./...
  run_step "go vet" go vet ./...
  run_step "go test -p 1" go test -p 1 ./...

  if [ "$SECURITY" -eq 1 ]; then
    require_cmd govulncheck
    run_step "govulncheck" govulncheck ./...
  fi

  if [ "$FULL" -eq 1 ]; then
    RACE_PKGS=(
      ./internal/agent ./cmd/artex ./internal/platform/config ./internal/data/db ./internal/data/evidence
      ./internal/security/guard ./internal/security/intercept ./internal/llm/llmpool ./internal/llm/llmrec ./internal/integrations/mcphttp
      ./internal/messaging/notify ./internal/interfaces/httpapi ./internal/contract/sidequestion ./internal/traffic
      ./internal/traffic/rewrite
    )
    run_step "go test -race -p 1" go test -race -p 1 "${RACE_PKGS[@]}"
  fi
fi

if want_web; then
  require_cmd node
  require_cmd npm
  require_cmd npx

  in_web() ( cd web && "$@" )
  web_step() {
    local command
    printf -v command '%q ' "$@"
    run_step "(cd web && ${command% })" in_web "$@"
  }

  list_web_suites() {
    suites=$(node -p 'Object.keys(require("./web/package.json").scripts)
      .filter(k => k.startsWith("test:")).join("\n")') || return "$?"
    if [ -z "$suites" ]; then
      echo "No test:* scripts found in web/package.json" >&2
      return 1
    fi
  }

  check_web() {
    local suites suite before=${#FAILED_STEPS[@]}
    if [ ! -d web/node_modules ] || [ web/package-lock.json -nt web/node_modules ]; then
      web_step npm ci
      if [ "${#FAILED_STEPS[@]}" -gt "$before" ]; then
        printf 'Skipping dependent web checks after npm ci failed.\n' >&2
        return 0
      fi
    fi
    if [ "$FULL" -eq 1 ]; then
      web_step npx biome ci .
    fi
    web_step npx tsc --noEmit
    run_step "read web/package.json test scripts" list_web_suites
    if [ -n "$suites" ]; then
      while IFS= read -r suite; do
        web_step npm run "$suite"
      done <<< "$suites"
    fi
    if [ "$FULL" -eq 1 ]; then
      web_step npm run build:static
    fi
  }
  check_web
fi

# The shell/python checks are part of neither --go-only nor --web-only: they
# are cheap and guard the install/update path used by every deployment.
if [ "$GO_ONLY" -eq 0 ] && [ "$WEB_ONLY" -eq 0 ]; then
  # A Python 3 that actually runs. On Windows python3 is often the Microsoft
  # Store alias, which only prints an install hint and exits 9009, while the
  # real interpreter is installed as python.
  PYTHON=""
  for candidate in python3 python; do
    if command -v "$candidate" >/dev/null 2>&1 \
       && "$candidate" -c 'import sys; sys.exit(0 if sys.version_info[0] == 3 else 1)' >/dev/null 2>&1; then
      PYTHON="$candidate"
      break
    fi
  done
  if [ -z "$PYTHON" ]; then
    printf 'missing prerequisite: a working Python 3 interpreter (python3 or python)\n' >&2
    exit 127
  fi
  if command -v shellcheck >/dev/null 2>&1; then
    run_step "shellcheck" shellcheck -S warning \
      install.sh update.sh start.sh build.sh scripts/backup.sh scripts/rotate-secrets.sh \
      scripts/ops/backup.sh scripts/ops/rotate-secrets.sh scripts/verify.sh \
      wordlists/fetch-seclists.sh \
      reset-password.sh scripts/release/extract-changelog-section.sh \
      scripts/release/test-extract-changelog-section.sh scripts/ci/test-docker-sock.sh \
      scripts/ci/test-verify.sh scripts/ci/test-build-packaging.sh
  else
    printf 'note: shellcheck is not installed; skipping the shellcheck step\n'
  fi
  run_step "posture check" "$PYTHON" scripts/security/posture_check_test.py
  run_step "benchmark tests" "$PYTHON" -m unittest discover -s scripts/benchmark -p 'test_*.py' -v
  run_step "changelog section tests" bash scripts/release/test-extract-changelog-section.sh
  # The docker socket tests bind real AF_UNIX sockets from python and bash;
  # Windows (Git Bash) gives a test run neither.
  case "$(uname -s)" in
    Linux|Darwin)
      run_step "docker socket tests" bash scripts/ci/test-docker-sock.sh
      ;;
    *)
      printf 'note: AF_UNIX sockets are unavailable on %s; skipping the docker socket tests\n' "$(uname -s)"
      ;;
  esac
  if command -v zip >/dev/null 2>&1; then
    run_step "build packaging tests" bash scripts/ci/test-build-packaging.sh
  else
    printf 'note: zip is not installed; skipping the build packaging tests\n'
  fi
  run_step "verification script tests" bash scripts/ci/test-verify.sh
fi

printf '\n'
if [ "${#FAILED_STEPS[@]}" -ne 0 ]; then
  printf 'verification FAILED, %d failed step(s)\n' "${#FAILED_STEPS[@]}" >&2
  printf '  - %s\n' "${FAILED_STEPS[@]}" >&2
  exit 1
fi
printf 'verification passed\n'
