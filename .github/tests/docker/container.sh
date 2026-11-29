#!/usr/bin/env bash
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/common.sh"

case "${1:-}" in
  start)
    : "${IMAGE:?IMAGE is required}" "${VERSION:?VERSION is required}"
    config_file="${2:?configuration path is required}"
    docker run -d --name userflow-ci-app --network host \
      -v "$config_file:/app/config.json:ro" "$IMAGE:$VERSION"
    for ((i=0; i<60; i++)); do
      if curl -fsS --max-time 2 "$BASE_URL/healthz" >/dev/null 2>&1; then
        request 200 GET /healthz
        json_body '.status == "UP"'
        exit 0
      fi
      if [[ "$(docker inspect -f '{{.State.Running}}' userflow-ci-app)" != true ]]; then
        docker logs userflow-ci-app >&2
        fail 'Container stopped before readiness'
      fi
      sleep 1
    done
    docker logs userflow-ci-app >&2
    fail 'Container did not become ready'
    ;;
  stop)
    docker logs userflow-ci-app
    docker stop -t 20 userflow-ci-app >/dev/null
    docker rm userflow-ci-app >/dev/null
    ;;
  *) fail 'Usage: container.sh start CONFIG | stop' ;;
esac
