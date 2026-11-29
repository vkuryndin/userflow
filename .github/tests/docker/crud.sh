#!/usr/bin/env bash
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/common.sh"

request 200 GET /api/users
json_body '. == []'
json_request 201 POST /api/users '{"name":"CI User","email":"ci@example.com"}'
json_body '(.id | type == "number") and .id > 0 and .name == "CI User" and .email == "ci@example.com"'
id=$(jq -er '.id' "$BODY")
printf '%s\n' "$id" > "$RUNNER_TEMP/userflow-ci-user-id"
request 200 GET "/api/users/$id"
json_body --argjson id "$id" '.id == $id and .name == "CI User" and .email == "ci@example.com"'
request 200 GET /api/users
json_body --argjson id "$id" 'length == 1 and .[0].id == $id and .[0].name == "CI User"'
json_request 200 PUT "/api/users/$id" '{"name":"Updated CI User","email":"updated@example.com"}'
json_body --argjson id "$id" '.id == $id and .name == "Updated CI User" and .email == "updated@example.com"'
request 200 GET "/api/users/$id"
json_body --argjson id "$id" '.id == $id and .name == "Updated CI User" and .email == "updated@example.com"'
request 204 DELETE "/api/users/$id"
[[ ! -s "$BODY" ]] || fail 'DELETE must return an empty body'
request 200 GET /api/users
json_body '. == []'
