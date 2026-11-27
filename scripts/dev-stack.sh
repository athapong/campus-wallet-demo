#!/usr/bin/env bash
# Run this worktree's own Compose stack on its own project name and host ports,
# so parallel worktrees never collide with each other or with the deployed stack.
#
#   scripts/dev-stack.sh <slot> [up|down|ps|logs]
#
# Slot N uses project cw-N, DB 25400+N, API 28000+N, web 23000+N.
set -euo pipefail

usage() {
  echo "usage: $0 <slot 1-99> [up|down|ps|logs]" >&2
  exit 2
}

[[ $# -ge 1 && $# -le 2 ]] || usage
slot=$1
cmd=${2:-up}
[[ $slot =~ ^[1-9][0-9]?$ ]] || usage

root=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
cd "$root"

export COMPOSE_PROJECT_NAME="cw-$slot"
export DB_HOST_PORT=$((25400 + slot))
export API_HOST_PORT=$((28000 + slot))
export WEB_HOST_PORT=$((23000 + slot))

if [[ ! -f .env.local ]]; then
  main=$(git worktree list --porcelain | awk '/^worktree /{print substr($0, 10); exit}')
  if [[ $main != "$root" && -f $main/.env.local ]]; then
    (umask 077 && cp "$main/.env.local" .env.local)
    echo "copied .env.local from the main checkout"
  else
    echo "no .env.local here or in the main checkout; copy .env.example to .env.local first" >&2
    exit 1
  fi
fi

case $cmd in
  up)
    docker compose up -d --build --wait
    echo "slot $slot up: api http://localhost:$API_HOST_PORT  web http://localhost:$WEB_HOST_PORT  db 127.0.0.1:$DB_HOST_PORT"
    ;;
  down) docker compose down -v --remove-orphans ;;
  ps) docker compose ps ;;
  logs) docker compose logs --no-color --tail=200 ;;
  *) usage ;;
esac
