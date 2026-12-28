#!/usr/bin/env bash
# Checks the verifier itself:
#   initial workspace  -> must FAIL the feature tests, and PASS every regression test
#   reference solution -> must PASS
#   each broken variant (verifier/mutants/m*.diff) -> must build and pass `go vet`,
#       and then be caught by at least one NAMED black-box test (--- FAIL: TestXxx).
#       A variant that does not build, or fails without a named test failing,
#       makes this script fail: that would be a false catch.
#   each correct alternative (verifier/mutants/alt*.diff) -> must PASS
# Needs: bash, Go >= 1.22, git (for `git apply`), grep, awk.
# Usage: scripts/selfcheck.sh            (variants one after another)
#        JOBS=4 scripts/selfcheck.sh     (4 variants at a time; needs bash >= 4.3)
set -uo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
jobs_max="${JOBS:-1}"

# verify <workspace> <output-file> [go test args...]: run the black-box verifier only.
verify() { local ws="$1" out="$2"; shift 2; (cd "$root/verifier" && WORKSPACE="$ws" go test -count=1 "$@" ./... >"$out" 2>&1); }
failed_tests() { grep -E '^[[:space:]]*--- FAIL: Test' "$1" | awk '{print $3}' | awk 'BEGIN{ORS=","} {print} END{}' | sed 's/,$//'; }

fail=0
echo "go: $(go version)"

if verify "$root/workspace" "$tmp/ws.out"; then
  echo "FAIL initial workspace passed the verifier"; fail=1
elif grep -q 'build .* failed' "$tmp/ws.out" || [ -z "$(failed_tests "$tmp/ws.out")" ]; then
  echo "FAIL initial workspace: verifier failed without a named test failing"; cat "$tmp/ws.out"; fail=1
else
  echo "ok   initial workspace fails: $(failed_tests "$tmp/ws.out")"
fi
if verify "$root/workspace" "$tmp/wsr.out" -run '^TestR'; then
  echo "ok   initial workspace passes all regression tests (TestR*)"
else
  echo "FAIL initial workspace fails a regression test"; cat "$tmp/wsr.out"; fail=1
fi
if verify "$root/solution" "$tmp/sol.out"; then
  echo "ok   reference solution passes"
else
  echo "FAIL reference solution"; cat "$tmp/sol.out"; fail=1
fi

# check_variant <diff>: writes one result line to $tmp/res/<name>; exit status 0 = ok.
mkdir -p "$tmp/res"
check_variant() {
  local d="$1" n v out res
  n="$(basename "$d" .diff)"; v="$tmp/v-$n"; out="$tmp/$n.out"; res="$tmp/res/$n"
  rm -rf "$v"; cp -r "$root/solution" "$v"
  if ! (cd "$v" && git apply -p2 "$d") >"$out" 2>&1; then
    echo "FAIL $n: patch does not apply: $(cat "$out")" >"$res"; return 1
  fi
  if ! (cd "$v" && go build ./... && go vet ./...) >"$out" 2>&1; then
    echo "FAIL $n: variant does not build / vet: $(cat "$out")" >"$res"; return 1
  fi
  if [[ "$n" == alt* ]]; then
    if verify "$v" "$out"; then echo "ok   $n (correct alternative) passes" >"$res"; return 0; fi
    { echo "FAIL $n (correct alternative) should pass"; cat "$out"; } >"$res"; return 1
  fi
  if verify "$v" "$out"; then echo "FAIL $n was NOT caught" >"$res"; return 1; fi
  local caught; caught="$(failed_tests "$out")"
  if grep -q 'build .* failed' "$out" || [ -z "$caught" ]; then
    { echo "FAIL $n: verifier failed but no named test failed (false catch)"; cat "$out"; } >"$res"; return 1
  fi
  echo "ok   $n is caught by: $caught" >"$res"
}

for d in "$root"/verifier/mutants/*.diff; do
  if [ "$jobs_max" -le 1 ]; then
    check_variant "$d"
  else
    while [ "$(jobs -rp | wc -l)" -ge "$jobs_max" ]; do wait -n; done
    check_variant "$d" &
  fi
done
wait
for d in "$root"/verifier/mutants/*.diff; do
  n="$(basename "$d" .diff)"
  cat "$tmp/res/$n" 2>/dev/null || { echo "FAIL $n: no result"; fail=1; continue; }
  head -n1 "$tmp/res/$n" | grep -q '^ok ' || fail=1
done
[ "$fail" = 0 ] && echo "selfcheck: all checks passed" || echo "selfcheck: FAILED"
exit $fail
