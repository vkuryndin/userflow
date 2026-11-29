#!/usr/bin/env bash
set -euo pipefail
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$DIR/common.sh"

profile="${1:?Specify low or high}"
case "$profile" in low|high) ;; *) fail 'Unknown rate-limit profile';; esac
profile_path="$DIR/../../config/rate-limit-$profile.json"
config_file="$RUNNER_TEMP/userflow-ci-$profile.json"
jq --slurpfile rate "$profile_path" '.rate_limit = $rate[0]' "$RUNNER_TEMP/userflow-ci.json" > "$config_file"
chmod 644 "$config_file"
bash "$DIR/container.sh" stop
bash "$DIR/container.sh" start "$config_file"

rps=$(jq -er '.rps' "$profile_path")
burst=$(jq -er '.burst' "$profile_path")
docker logs userflow-ci-app 2>&1 | jq -es --argjson rps "$rps" --argjson burst "$burst" \
  'any(.[]; .msg == "server started" and .rate_limit_enabled == true and .rate_limit_rps == $rps and .burst == $burst)' >/dev/null \
  || fail 'Container did not report the configured rate limit'
pass "Active rate limit: $rps RPS, burst $burst"

# Concurrent requests exercise the actual binary. This is a functional test, not a benchmark.
work=$(mktemp -d "$RUNNER_TEMP/userflow-rate-XXXXXX")
trap 'rm -rf "$work"' EXIT
pids=()
for ((i=1; i<=24; i++)); do
  (
    curl -sS --max-time 10 -o "$work/$i.body" -w '%{http_code}\n' "$BASE_URL/api/users" > "$work/$i.code"
  ) &
  pids+=("$!")
done
for pid in "${pids[@]}"; do wait "$pid" || fail 'HTTP transport error'; done
ok=0
limited=0
for ((i=1; i<=24; i++)); do
  case "$(cat "$work/$i.code")" in
    200) jq -e '. == []' "$work/$i.body" >/dev/null || fail 'Invalid successful response'; ok=$((ok+1));;
    429) jq -e '.error == "too many requests"' "$work/$i.body" >/dev/null || fail 'Invalid 429 response'; limited=$((limited+1));;
    *) fail "Unexpected HTTP response: $(cat "$work/$i.code")";;
  esac
done
if [[ "$profile" == low ]]; then
  ((ok > 0 && limited > 0)) || fail "Expected both 200 and 429; got 200=$ok, 429=$limited"
else
  ((ok == 24 && limited == 0)) || fail "Expected 24 successes; got 200=$ok, 429=$limited"
fi
pass "$profile profile: HTTP 200=$ok, HTTP 429=$limited"
read_metrics
metric_equals 'http_requests_total{endpoint="/api/users",method="GET",status="200"}' "$ok"
metric_equals 'http_request_duration_seconds_count{endpoint="/api/users",method="GET"}' 24
if [[ "$profile" == low ]]; then
  metric_equals 'http_requests_total{endpoint="/api/users",method="GET",status="429"}' "$limited"
  metric_equals 'http_errors_total{endpoint="/api/users",method="GET",status="429"}' "$limited"
else
  metric_absent 'http_requests_total{endpoint="/api/users",method="GET",status="429"}'
  metric_absent 'http_errors_total{endpoint="/api/users",method="GET",status="429"}'
fi
