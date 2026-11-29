#!/usr/bin/env bash
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/common.sh"

id=$(cat "$RUNNER_TEMP/userflow-ci-user-id")
error_body() { json_body '.error | type == "string" and length > 0'; }

json_request 400 POST /api/users '{"name":"CI User","email":"invalid"}'
error_body
json_request 400 POST /api/users '{"name":"","email":"ci@example.com"}'
error_body
json_request 400 POST /api/users '{'
error_body
json_request 400 POST /api/users '{"name":"CI User","email":"ci@example.com","unknown":true}'
error_body
request 400 GET /api/users/not-an-id
error_body
request 404 GET "/api/users/$id"
error_body
json_request 404 PUT "/api/users/$id" '{"name":"Missing","email":"missing@example.com"}'
error_body
request 404 DELETE "/api/users/$id"
error_body
request 404 GET /not-found
error_body
request 405 PATCH /api/users
error_body
request 200 GET /api/users
json_body '. == []'
