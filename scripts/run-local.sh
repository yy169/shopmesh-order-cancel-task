#!/usr/bin/env bash
# Start both services from a workspace (default: ./workspace) for manual use.
# Usage: scripts/run-local.sh [workspace-dir]     (Ctrl-C stops both)
# Listens on 127.0.0.1:8081 (inventory-svc) and 127.0.0.1:8080 (order-svc);
# stop any older copy first, or the new one cannot bind and you talk to the old one.
set -euo pipefail
ws="$(cd "${1:-$(dirname "$0")/../workspace}" && pwd)"
cd "$ws"
exe=""; [ "$(go env GOOS)" = "windows" ] && exe=".exe"
mkdir -p .bin
go build -o ".bin/inventory-svc$exe" ./cmd/inventory-svc
go build -o ".bin/order-svc$exe" ./cmd/order-svc
INVENTORY_ADDR=127.0.0.1:8081 ".bin/inventory-svc$exe" & inv=$!
ORDER_ADDR=127.0.0.1:8080 INVENTORY_URL=http://127.0.0.1:8081 ".bin/order-svc$exe" & ord=$!
trap 'kill $inv $ord 2>/dev/null' EXIT INT TERM
echo "inventory-svc http://127.0.0.1:8081   order-svc http://127.0.0.1:8080"
wait
