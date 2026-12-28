#!/usr/bin/env bash
# Checks the verifier itself:
#   initial workspace  -> must FAIL (feature missing), regression tests must PASS
#   reference solution -> must PASS
#   each broken variant (verifier/mutants/m*.diff) -> must FAIL
#   alternative correct variant (alt1) -> must PASS
set -uo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
v() { (cd "$root/verifier" && WORKSPACE="$1" go test -count=1 ./... >"$tmp/out" 2>&1); }
fail=0
echo "go: $(go version)"
v "$root/workspace" && { echo "FAIL: initial workspace passed"; fail=1; } || echo "ok   initial workspace fails the feature tests"
(cd "$root/verifier" && WORKSPACE="$root/workspace" go test -count=1 -run 'TestR' ./... >/dev/null 2>&1) && echo "ok   initial workspace passes all regression tests" || { echo "FAIL: regression on initial"; fail=1; }
v "$root/solution" && echo "ok   reference solution passes" || { echo "FAIL: solution"; cat "$tmp/out"; fail=1; }
for d in "$root"/verifier/mutants/*.diff; do
  n="$(basename "$d" .diff)"; rm -rf "$tmp/v"; cp -r "$root/solution" "$tmp/v"
  (cd "$tmp/v" && git apply -p2 "$d") || { echo "FAIL: patch $n"; fail=1; continue; }
  if [[ "$n" == alt* ]]; then
    v "$tmp/v" && echo "ok   $n (correct alternative) passes" || { echo "FAIL: $n should pass"; cat "$tmp/out"; fail=1; }
  else
    v "$tmp/v" && { echo "FAIL: $n should be caught"; fail=1; } || echo "ok   $n is caught: $(grep -E '^--- FAIL' "$tmp/out" | awk '{print $3}' | paste -sd, -)"
  fi
done
exit $fail
