#!/usr/bin/env bash
# Runs an automated multi-agent playtest against a fresh local deterministic
# devserver and writes a bug report bundle. Does not touch production.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$ROOT"

for required in go bun curl python3; do
  if ! command -v "$required" >/dev/null 2>&1; then
    echo "run_test.sh: missing required command: $required" >&2
    exit 1
  fi
done

SEED="${RUNE_SEED:-1}"
REPORT_DIR="${RUNE_REPORT_DIR:-$ROOT/playtest-reports/$(date -u +%Y%m%d-%H%M%S)}"
if [ -n "${RUNE_PORT:-}" ]; then
  PORT="$RUNE_PORT"
else
  PORT="$(python3 - <<'PY'
import socket
s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
s.bind(("127.0.0.1", 0))
print(s.getsockname()[1])
s.close()
PY
)"
fi

mkdir -p "$REPORT_DIR"
BIN_DIR="$(mktemp -d)"
SERVER_PID=""
cleanup() {
  if [ -n "$SERVER_PID" ]; then
    kill "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  rm -rf "$BIN_DIR"
}
trap cleanup EXIT

echo "Building local dev server..."
go build -o "$BIN_DIR/devserver" ./cmd/devserver

echo "Starting local dev server on http://127.0.0.1:$PORT (seed=$SEED)..."
"$BIN_DIR/devserver" -address=http://127.0.0.1 -port="$PORT" -seed="$SEED" \
  >"$REPORT_DIR/server.log" 2>&1 &
SERVER_PID=$!

ready=0
for _ in $(seq 1 100); do
  if curl -fsS "http://127.0.0.1:$PORT/healthz" >/dev/null 2>&1; then
    ready=1
    break
  fi
  if ! kill -0 "$SERVER_PID" 2>/dev/null; then
    break
  fi
  sleep 0.1
done
if [ "$ready" -ne 1 ]; then
  echo "run_test.sh: dev server failed to become healthy; server log:" >&2
  tail -n 40 "$REPORT_DIR/server.log" >&2 || true
  exit 1
fi

if [ -z "${RUNE_AGENT_MODEL:-}" ] && [ -z "${RUNE_AGENT_BASE_URL:-}" ]; then
  echo "Using default local model endpoint http://10.0.0.85:9292/v1 (set RUNE_AGENT_BASE_URL / RUNE_AGENT_MODEL to override)."
fi

set +e
bun run "$ROOT/tools/agent-playtest/playtest.ts" \
  --base-url "http://127.0.0.1:$PORT" \
  --seed "$SEED" \
  --report-dir "$REPORT_DIR" \
  "$@"
status=$?
set -e

echo "Playtest report directory: $REPORT_DIR"
if [ -f "$REPORT_DIR/report.md" ]; then
  echo "Report: $REPORT_DIR/report.md"
fi
if [ "$status" -ne 0 ]; then
  echo "run_test.sh: playtest exited with status $status" >&2
fi
exit "$status"
