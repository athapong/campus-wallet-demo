#!/usr/bin/env bash
# Live check: the API reports healthy, the web app serves its page, and the
# web container proxies /api/ to the API.
set -euo pipefail

API_URL=${API_URL:-http://localhost:8080}
WEB_URL=${WEB_URL:-http://localhost:3000}

check() {
  local name=$1 url=$2 want=$3 body
  if ! body=$(curl -fsS --max-time 10 "$url"); then
    echo "FAIL $name: GET $url" >&2
    exit 1
  fi
  if [[ $body != *"$want"* ]]; then
    echo "FAIL $name: GET $url did not contain '$want'" >&2
    exit 1
  fi
  echo "ok   $name"
}

check "api healthz" "$API_URL/healthz" '"status":"ok"'
check "web index" "$WEB_URL/" '<div id="root">'
check "web proxies /api/" "$WEB_URL/api/healthz" '"status":"ok"'
