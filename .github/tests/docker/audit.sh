#!/usr/bin/env bash
set -euo pipefail
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$DIR/common.sh"

id=$(cat "$RUNNER_TEMP/userflow-ci-user-id")
go run -mod=readonly "$DIR/audit.go" "$RUNNER_TEMP/userflow-ci.json" "$id"
logs="$RUNNER_TEMP/userflow-ci-logs.jsonl"
# Wait for the asynchronous notifications and negative-request logging as well.
for ((i=0; i<30; i++)); do
  docker logs userflow-ci-app > "$logs" 2>&1
  if jq -es --argjson id "$id" '
    ([.[] | select(.msg == "notification" and .user_id == $id) | .action] | sort) == ["CREATE","DELETE","UPDATE"]
    and ([.[] | select(.msg == "request rejected") ] | length) == 10
    and (any(.[]; .msg == "audit storage failed") | not)
  ' "$logs" >/dev/null; then
    pass 'All three notifications, ten error logs and no audit-storage failures'
    exit 0
  fi
  sleep 1
done
cat "$logs" >&2
fail 'Missing notifications/error logs or audit storage failed'
