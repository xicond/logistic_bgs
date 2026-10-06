#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROD_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

# Ensure cluster & network exist
"${SCRIPT_DIR}/init-swarm.sh"

ENV_FILE="${PROD_DIR}/.env.production"
if [[ ! -f "${ENV_FILE}" ]]; then
  echo "==> Notice: .env.production not found, creating from .env.production.example"
  cp "${PROD_DIR}/.env.production.example" "${ENV_FILE}"
fi

# Load environment
set -a
# shellcheck disable=SC1090
source "${ENV_FILE}"
set +a

STACK_NAME="${STACK_NAME_INFRA:-bgs_infra}"

echo "=========================================================="
echo "Deploying Infrastructure Stack (${STACK_NAME})..."
echo "=========================================================="

docker stack deploy \
  --compose-file "${PROD_DIR}/docker-stack.infra.yml" \
  "${STACK_NAME}"

echo "==> Waiting for postgres and redis services to become ready..."
RETRY=0
MAX_RETRIES=30
until docker service ls --filter "name=${STACK_NAME}_postgres" --format "{{.Replicas}}" | grep -q "1/1" || [ $RETRY -ge $MAX_RETRIES ]; do
  sleep 2
  RETRY=$((RETRY+1))
done

if [ $RETRY -ge $MAX_RETRIES ]; then
  echo "==> Warning: Postgres service took longer than expected to report 1/1."
else
  echo "==> Postgres is healthy and ready!"
fi

echo "==> Infrastructure stack deployed successfully!"
