#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
export JWT_SECRET="${JWT_SECRET:-local-shutdown-probe-secret-change-this-123456}"
export ADDR="127.0.0.1:18081"
BIN="$(mktemp -u /tmp/addiseats-api-probe.XXXXXX)"
go build -o "$BIN" ./cmd/api
"$BIN" > /tmp/addiseats-shutdown-probe.log 2>&1 &
PID=$!
cleanup(){ kill "$PID" 2>/dev/null || true; wait "$PID" 2>/dev/null || true; rm -f "$BIN"; }
trap cleanup EXIT
for _ in $(seq 1 50); do if curl -fsS http://127.0.0.1:18081/v1/healthcheck >/dev/null 2>&1; then break; fi; sleep 0.2; done
curl -fsS http://127.0.0.1:18081/v1/healthcheck >/dev/null
START=$(date +%s)
kill -TERM "$PID"
wait "$PID"
trap - EXIT
ELAPSED=$(( $(date +%s) - START ))
rm -f "$BIN"
if [ "$ELAPSED" -gt 20 ]; then echo "Shutdown exceeded 20 seconds"; exit 1; fi
echo "Graceful shutdown completed in ${ELAPSED}s"
