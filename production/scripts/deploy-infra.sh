#!/usr/bin/env bash
set -euo pipefail

ARG_PORT="${1:-}"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROD_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

# Ensure cluster & network exist
"${SCRIPT_DIR}/init-swarm.sh"

# Load environment configuration (.env first, then .env.example fallback)
if [[ -f "${PROD_DIR}/.env" ]]; then
  set -a
  # shellcheck disable=SC1090
  source "${PROD_DIR}/.env"
  set +a
elif [[ -f "${PROD_DIR}/.env.example" ]]; then
  set -a
  # shellcheck disable=SC1090
  source "${PROD_DIR}/.env.example"
  set +a
fi

if [[ -n "${ARG_PORT}" ]]; then
  export DB_EXPOSE_PORT="${ARG_PORT}"
else
  export DB_EXPOSE_PORT="${DB_EXPOSE_PORT:-5432}"
fi

STACK_NAME="${STACK_NAME_INFRA:-bgs_infra}"

echo "=========================================================="
echo "Deploying Infrastructure Stack (${STACK_NAME})..."
echo "Postgres Port:  ${DB_EXPOSE_PORT} (Published: ${DB_EXPOSE_PORT}->5432)"
echo "=========================================================="

# Check if postgres service already has a different published port
CURRENT_PORT=$(docker service inspect "${STACK_NAME}_postgres" --format '{{range .Endpoint.Ports}}{{if eq .TargetPort 5432}}{{.PublishedPort}}{{end}}{{end}}' 2>/dev/null || true)
if [[ -n "${CURRENT_PORT}" && "${CURRENT_PORT}" != "${DB_EXPOSE_PORT}" ]]; then
  echo "==> Port change detected on postgres service (${CURRENT_PORT} -> ${DB_EXPOSE_PORT})."
  echo "==> Removing existing infra stack to release published port ${CURRENT_PORT}..."
  docker stack rm "${STACK_NAME}" || true
  sleep 4
fi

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
  echo "==> Postgres is healthy and ready on published port ${DB_EXPOSE_PORT}!"
fi

echo "==> Infrastructure stack deployed successfully!"
