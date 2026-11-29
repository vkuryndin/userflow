#!/usr/bin/env bash
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/common.sh"

read_metrics
metric_equals 'http_requests_total{endpoint="/api/users",method="GET",status="200"}' 4
metric_equals 'http_requests_total{endpoint="/api/users",method="POST",status="201"}' 1
metric_equals 'http_requests_total{endpoint="/api/users/{id}",method="GET",status="200"}' 2
metric_equals 'http_requests_total{endpoint="/api/users/{id}",method="PUT",status="200"}' 1
metric_equals 'http_requests_total{endpoint="/api/users/{id}",method="DELETE",status="204"}' 1
metric_equals 'http_requests_total{endpoint="/api/users",method="POST",status="400"}' 4
metric_equals 'http_errors_total{endpoint="/api/users",method="POST",status="400"}' 4
metric_equals 'http_errors_total{endpoint="/api/users/{id}",method="GET",status="400"}' 1
metric_equals 'http_errors_total{endpoint="/api/users/{id}",method="GET",status="404"}' 1
metric_equals 'http_errors_total{endpoint="/api/users/{id}",method="PUT",status="404"}' 1
metric_equals 'http_errors_total{endpoint="/api/users/{id}",method="DELETE",status="404"}' 1
metric_equals 'http_errors_total{endpoint="unmatched",method="GET",status="404"}' 1
metric_equals 'http_errors_total{endpoint="unmatched",method="PATCH",status="405"}' 1
metric_equals 'http_request_duration_seconds_count{endpoint="/api/users",method="GET"}' 4
metric_equals 'http_request_duration_seconds_count{endpoint="/api/users",method="POST"}' 5
metric_equals 'http_request_duration_seconds_bucket{endpoint="/api/users",method="POST",le="+Inf"}' 5
awk '$1 == "http_request_duration_seconds_sum{endpoint=\"/api/users\",method=\"GET\"}" && $2 >= 0 { ok=1 } END { exit !ok }' "$METRICS" || fail 'Missing latency sum'
pass 'Latency histogram sum present'
metric_equals audit_storage_errors_total 0
for metric in go_goroutines go_threads process_cpu_seconds_total process_resident_memory_bytes; do
  grep -q "^$metric " "$METRICS" || fail "Missing $metric"
  pass "$metric present"
done
