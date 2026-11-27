#!/usr/bin/env bash
# Deploy this checkout as a Compose stack, then run every smoke script against it.
# The deploy workflow runs it on the self-hosted runner after a human merge.
#
# Inputs (environment, with defaults):
#   COMPOSE_PROJECT_NAME  campus-wallet-deploy
#   ENV_SOURCE            $HOME/.config/campus-wallet-demo/.env.local
#   API_HOST_PORT         8080
#   WEB_HOST_PORT         3000
#   DB_HOST_PORT          5432
#
# Agent verification on another project and ports:
#   COMPOSE_PROJECT_NAME=cw-4-verify API_HOST_PORT=28004 WEB_HOST_PORT=23004 DB_HOST_PORT=25404 ENV_SOURCE=/path/to/throwaway.conf scripts/deploy.sh
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

: "${COMPOSE_PROJECT_NAME:=campus-wallet-deploy}"
: "${ENV_SOURCE:=$HOME/.config/campus-wallet-demo/.env.local}"
: "${API_HOST_PORT:=8080}"
: "${WEB_HOST_PORT:=3000}"
: "${DB_HOST_PORT:=5432}"
export COMPOSE_PROJECT_NAME API_HOST_PORT WEB_HOST_PORT DB_HOST_PORT

if [[ ! -f $ENV_SOURCE || ! -r $ENV_SOURCE ]]; then
  echo "deploy: config file not found or unreadable: $ENV_SOURCE" >&2
  echo "deploy: the runner host keeps it at \$HOME/.config/campus-wallet-demo/.env.local (mode 600); set ENV_SOURCE to use another file" >&2
  exit 1
fi

# cp onto an existing file keeps that file's mode, so remove it first to get 600.
if [[ ! $ENV_SOURCE -ef .env.local ]]; then
  rm -f .env.local
  (umask 077 && cp "$ENV_SOURCE" .env.local)
fi

echo "deploy: project $COMPOSE_PROJECT_NAME, api $API_HOST_PORT, web $WEB_HOST_PORT, db $DB_HOST_PORT"
if ! docker compose up -d --build --wait --remove-orphans; then
  echo "deploy: docker compose up failed" >&2
  docker compose ps -a >&2 || true
  docker compose logs --no-color --tail=100 >&2 || true
  exit 1
fi

export API_URL="http://127.0.0.1:$API_HOST_PORT"
export WEB_URL="http://127.0.0.1:$WEB_HOST_PORT"
for script in scripts/smoke/*.sh; do
  echo "== $script"
  "$script"
done

echo "deploy: $COMPOSE_PROJECT_NAME healthy, api $API_URL  web $WEB_URL"
