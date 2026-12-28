#!/usr/bin/env bash
# Start both services from a workspace (default: ./workspace) for manual use.
# Usage: scripts/run-local.sh [workspace-dir]     (Ctrl-C stops both)
# Listens on 127.0.0.1:8081 (inventory-svc) and 127.0.0.1:8080 (order-svc);
# stop any older copy first, or the new one cannot bind and you talk to the old one.
# The binaries are built into a temporary directory that is removed on exit,
# so nothing is left behind in the workspace.
set -euo pipefail
ws="$(cd "${1:-$(dirname "$0")/../workspace}" && pwd)"
cd "$ws"
exe=""; [ "$(go env GOOS)" = "windows" ] && exe=".exe"
bin_dir="$(mktemp -d)"
inv=""; ord=""
cleanup() {
  [ -n "$inv" ] && kill "$inv" 2>/dev/null
  [ -n "$ord" ] && kill "$ord" 2>/dev/null
  wait 2>/dev/null
  rm -rf "$bin_dir"
}
trap cleanup EXIT
trap 'exit 130' INT TERM
go build -o "$bin_dir/inventory-svc$exe" ./cmd/inventory-svc
go build -o "$bin_dir/order-svc$exe" ./cmd/order-svc
INVENTORY_ADDR=127.0.0.1:8081 "$bin_dir/inventory-svc$exe" & inv=$!
ORDER_ADDR=127.0.0.1:8080 INVENTORY_URL=http://127.0.0.1:8081 "$bin_dir/order-svc$exe" & ord=$!
echo "inventory-svc http://127.0.0.1:8081   order-svc http://127.0.0.1:8080"
wait
