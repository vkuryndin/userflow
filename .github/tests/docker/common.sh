#!/usr/bin/env bash
set -euo pipefail

BASE_URL="${BASE_URL:-http://127.0.0.1:8080}"
: "${RUNNER_TEMP:?RUNNER_TEMP is required}"

fail() { echo "FAIL: $*" >&2; exit 1; }
pass() { echo "PASS: $*"; }

# Stores the response in BODY for subsequent JSON assertions.
request() {
  local expected="$1" method="$2" path="$3" code
  shift 3
  BODY="$RUNNER_TEMP/userflow-http-response.json"
  code=$(curl --silent --show-error --max-time 10 -o "$BODY" -w '%{http_code}' \
    -X "$method" "$BASE_URL$path" "$@")
  if [[ "$code" != "$expected" ]]; then
    cat "$BODY" >&2
    fail "$method $path: expected $expected, got $code"
  fi
  pass "$method $path -> $code"
}

json_body() { jq -e "$@" "$BODY" >/dev/null || fail "Unexpected JSON response: $(cat "$BODY")"; }
json_request() { request "$1" "$2" "$3" -H 'Content-Type: application/json' --data-binary "$4"; }

# Prometheus exposes labels in lexical order. Match the entire sample name.
metric_equals() {
  local name="$1" expected="$2"
  awk -v name="$name" -v expected="$expected" '$1 == name && $2 == expected { found=1 } END { exit !found }' "$METRICS" \
    || fail "Expected metric $name = $expected"
  pass "$name = $expected"
}

metric_absent() {
  local name="$1"
  awk -v name="$name" '$1 == name { found=1 } END { exit found }' "$METRICS" \
    || fail "Unexpected metric $name"
  pass "$name absent"
}

read_metrics() {
  METRICS="$RUNNER_TEMP/userflow-metrics.txt"
  curl -fsS --max-time 10 "$BASE_URL/metrics" > "$METRICS"
}
