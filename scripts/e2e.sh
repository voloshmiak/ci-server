#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

PORT="${CI_PORT:-8080}"
BASE="http://localhost:${PORT}/api"
DEADLINE_SECONDS="${E2E_TIMEOUT:-180}"
export CI_PORT="$PORT"

fail() {
    echo "FAIL: $*" >&2
    docker compose logs --tail 40 >&2 || true
    exit 1
}

cleanup() {
    if [ "${E2E_KEEP:-0}" != "1" ]; then
        docker compose down >/dev/null 2>&1 || true
    fi
}
trap cleanup EXIT

if python3 -c "" >/dev/null 2>&1; then
    PYTHON=python3
else
    PYTHON=python
fi

py() {
    "$PYTHON" -c "$@"
}

graph() {
    curl -fsS "${BASE}/graph" 2>/dev/null || true
}

statuses() {
    py '
import json, sys
try:
    nodes = json.load(sys.stdin)["nodes"]
except Exception:
    nodes = []
for n in nodes:
    print(n["name"], n.get("status", ""))
'
}

project_id() {
    py '
import json, sys
name = sys.argv[1]
for n in json.load(sys.stdin)["nodes"]:
    if n["name"] == name:
        print(n["id"])
' "$1"
}

project_count() {
    py '
import json, sys
print(len(json.load(sys.stdin)["nodes"]))
'
}

docker compose down -v >/dev/null 2>&1 || true

start=$(date +%s)
docker compose up -d --build
started=$(date +%s)
echo "stack started in $((started - start))s"

first_done=""
while :; do
    now=$(date +%s)
    elapsed=$((now - started))
    [ "$elapsed" -le "$DEADLINE_SECONDS" ] || fail "builds not finished within ${DEADLINE_SECONDS}s"
    current=$(graph | statuses)
    if [ -z "$first_done" ] && echo "$current" | grep -Eq ' (success|failed)$'; then
        first_done=$(date +%s)
        echo "first finished build after $((first_done - start))s from up"
    fi
    ok=1
    for name in core api web app; do
        echo "$current" | grep -qx "$name success" || ok=0
    done
    echo "$current" | grep -qx "broken-demo failed" || ok=0
    [ "$ok" = 1 ] && break
    sleep 3
done
echo "all builds finished after $(( $(date +%s) - start ))s from up"
echo "$current"

graph_json=$(graph)

build_interval() {
    local id
    id=$(echo "$graph_json" | project_id "$1")
    curl -fsS "${BASE}/projects/${id}" | py '
import json, sys
b = json.load(sys.stdin)["builds"][0]
print(b["startedAt"], b["finishedAt"])
'
}

read -r api_start api_end <<<"$(build_interval api)"
read -r web_start web_end <<<"$(build_interval web)"
py '
import sys
from datetime import datetime
def t(s):
    return datetime.fromisoformat(s.replace("Z", "+00:00"))
a0, a1, w0, w1 = (t(x) for x in sys.argv[1:5])
sys.exit(0 if a0 < w1 and w0 < a1 else 1)
' "$api_start" "$api_end" "$web_start" "$web_end" || fail "api and web builds did not overlap"
echo "api and web builds overlapped"

broken_id=$(echo "$graph_json" | project_id broken-demo)
build_id=$(curl -fsS "${BASE}/projects/${broken_id}" | py '
import json, sys
print(json.load(sys.stdin)["builds"][0]["id"])
')
curl -fsS "${BASE}/builds/${build_id}/logs" | py '
import json, sys
text = "".join(c["text"] for c in json.load(sys.stdin))
sys.exit(0 if "broken on purpose" in text else 1)
' || fail "broken-demo log does not contain 'broken on purpose'"
echo "broken-demo log contains 'broken on purpose'"

docker compose restart
for _ in $(seq 1 90); do
    count=$(graph | project_count 2>/dev/null || echo 0)
    [ "$count" = 5 ] && break
    sleep 2
done
[ "${count:-0}" = 5 ] || fail "expected 5 projects after restart, got ${count:-0}"
for _ in $(seq 1 5); do
    sleep 2
    count=$(graph | project_count 2>/dev/null || echo 0)
    [ "$count" -le 5 ] || fail "project count grew to ${count} after restart"
done
echo "5 projects after restart"

CI_PORT=18080 docker compose config | grep -q 'published: "18080"' || fail "CI_PORT is not applied to the api port mapping"
echo "CI_PORT mapping ok"

if [ -n "${SELF_REPO_URL:-}" ]; then
    self_branch="${SELF_REPO_BRANCH:-main}"
    payload=$(py '
import json, sys
print(json.dumps({"name": "ci-server", "repoUrl": sys.argv[1], "branch": sys.argv[2]}))
' "$SELF_REPO_URL" "$self_branch")
    self_id=$(curl -fsS -X POST -H 'Content-Type: application/json' -d "$payload" "${BASE}/projects" | py '
import json, sys
print(json.load(sys.stdin)["id"])
') || fail "could not create the self-build project"
    curl -fsS -X POST "${BASE}/projects/${self_id}/runs" >/dev/null || fail "could not trigger the self-build run"
    self_start=$(date +%s)
    self_status=""
    while :; do
        elapsed=$(( $(date +%s) - self_start ))
        [ "$elapsed" -le "$DEADLINE_SECONDS" ] || fail "self-build not finished within ${DEADLINE_SECONDS}s"
        self_status=$(graph | statuses | awk '$1 == "ci-server" {print $2}')
        case "$self_status" in
            success | failed) break ;;
        esac
        sleep 3
    done
    self_build_id=$(curl -fsS "${BASE}/projects/${self_id}" | py '
import json, sys
print(json.load(sys.stdin)["builds"][0]["id"])
')
    if [ "$self_status" != "success" ]; then
        curl -fsS "${BASE}/builds/${self_build_id}/logs" | py '
import json, sys
print("".join(c["text"] for c in json.load(sys.stdin))[-3000:])
' >&2 || true
        fail "self-build finished with status ${self_status}"
    fi
    echo "self-build succeeded after $(( $(date +%s) - self_start ))s"
    curl -fsS "${BASE}/builds/${self_build_id}/logs" | py '
import json, sys
print("".join(c["text"] for c in json.load(sys.stdin))[-1500:])
'
fi

echo "e2e passed"
