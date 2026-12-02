#!/usr/bin/env bash
# Tests: headprobe avoids a slow backend, respects weights, retries on other
# servers when one is dead, stops using a failing server, answers 5xx when all
# are dead, and reports and resets its state through the admin API.
set -u
cd "$(dirname "$0")"
CADDY=../caddy
PIDS=()
cleanup() { kill "${PIDS[@]}" 2>/dev/null; }
trap cleanup EXIT

python3 backend.py 9001 0 & PIDS+=($!)
python3 backend.py 9002 0 & PIDS+=($!)
python3 backend.py 9003 0.05 & PIDS+=($!)
$CADDY run --config Caddyfile >caddy.log 2>&1 & PIDS+=($!)
sleep 2

PASS=0; FAIL=0
check() { if [ "$2" = "true" ]; then echo "  PASS  $1"; PASS=$((PASS+1)); else echo "  FAIL  $1"; FAIL=$((FAIL+1)); fi; }
load()  { seq "$2" | xargs -P 40 -I{} curl -s --max-time 5 "$1"; }
count() { printf '%s\n' "$1" | grep -c "^$2\$"; }
picks() { curl -s localhost:2019/headprobe/stats | python3 -c "
import sys, json
d = json.load(sys.stdin)['$1']
print(sum(s['picks'] for s in d if '$2' == 'all' or s['dial'] == '$2'))"; }

echo "1) Baseline: random, one slow backend (9003)"
out=$(load http://127.0.0.1:8084/ 1500)
rr_slow=$(count "$out" 9003)
echo "     9003 got $rr_slow of 1500"

echo "2) headprobe, same slow backend"
out=$(load http://127.0.0.1:8080/ 1500)
a=$(count "$out" 9001); b=$(count "$out" 9002); c=$(count "$out" 9003)
echo "     hits 9001/9002/9003 = $a / $b / $c"
check "all 1500 requests were served"            "$([ $((a+b+c)) -eq 1500 ] && echo true || echo false)"
check "slow backend gets fewer than with random" "$([ "$c" -lt "$rr_slow" ] && echo true || echo false)"
check "slow backend gets under 20% of requests"  "$([ $((c*100/1500)) -lt 20 ] && echo true || echo false)"

echo "3) Weights 3:1 (expect about 75% / 25%)"
out=$(load http://127.0.0.1:8081/ 2000)
a=$(count "$out" 9001); b=$(count "$out" 9002)
pct=$(( a * 100 / (a+b) ))
echo "     hits 9001/9002 = $a / $b  (9001 share = ${pct}%)"
check "all requests served"                      "$([ $((a+b)) -eq 2000 ] && echo true || echo false)"
check "weight 3 server gets 65-85% of requests"  "$([ "$pct" -ge 65 ] && [ "$pct" -le 85 ] && echo true || echo false)"

echo "4) Retries: two good servers plus one dead server (9099)"
out=$(load http://127.0.0.1:8082/ 1500)
a=$(count "$out" 9001); b=$(count "$out" 9002)
dead=$(picks retry 127.0.0.1:9099)
echo "     served by 9001/9002 = $a / $b   dead server tried $dead times"
check "all requests served despite the dead server" "$([ $((a+b)) -eq 1500 ] && echo true || echo false)"
check "the dead server really was tried"            "$([ "$dead" -gt 0 ] && echo true || echo false)"
check "health check: dead server tried under 200 times" "$([ "$dead" -lt 200 ] && echo true || echo false)"

echo "5) Retries: every server dead"
code=$(curl -s -o /dev/null --max-time 10 -w '%{http_code}' localhost:8083/)
echo "     HTTP status = $code"
check "answers with a 5xx error instead of hanging" "$([ "$code" -ge 500 ] 2>/dev/null && echo true || echo false)"

echo "6) stats and reset"
p=$(picks main all)
check "stats shows picks for main"               "$([ "$p" -gt 0 ] && echo true || echo false)"
curl -s -X POST localhost:2019/headprobe/reset >/dev/null
p=$(picks main all)
check "reset clears the pick counters"           "$([ "$p" -eq 0 ] && echo true || echo false)"

echo; echo "Result: $PASS passed, $FAIL failed"
[ "$FAIL" = 0 ]
