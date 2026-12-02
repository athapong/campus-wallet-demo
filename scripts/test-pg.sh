#!/usr/bin/env bash
# Runs the Go tests against a throwaway PostgreSQL 16 container, then removes it.
# Extra arguments go to go test, for example:
#   scripts/test-pg.sh -run 'TestPG_|TestPGStore|TestRules' -v
# The credentials are test-only and live only as long as the container.
set -euo pipefail
cd "$(dirname "$0")/.."

name="cw-test-pg-$$"
docker run -d --rm --name "$name" \
  -e POSTGRES_USER=cwtest -e POSTGRES_PASSWORD=cwtest -e POSTGRES_DB=cwtest \
  -p 127.0.0.1::5432 postgres:16-alpine >/dev/null
trap 'docker rm -f "$name" >/dev/null 2>&1 || true' EXIT

# -h 127.0.0.1 waits for the real server, not the socket-only one initdb runs first.
ready=""
for _ in $(seq 60); do
  if docker exec "$name" pg_isready -q -h 127.0.0.1 -U cwtest -d cwtest; then
    ready=1
    break
  fi
  sleep 1
done
if [ -z "$ready" ]; then
  echo "test-pg: PostgreSQL did not become ready" >&2
  exit 1
fi

port=$(docker port "$name" 5432/tcp | head -n 1 | sed 's/.*://')
echo "test-pg: postgres:16-alpine $name on 127.0.0.1:$port" >&2

export PGPASSWORD=cwtest
export CW_TEST_DATABASE_URL="postgres://cwtest@127.0.0.1:${port}/cwtest?sslmode=disable"
export CW_REQUIRE_PG=1
go test -race ./... ${@+"$@"}
