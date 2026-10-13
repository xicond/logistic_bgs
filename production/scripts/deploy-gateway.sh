#!/usr/bin/env bash
set -euo pipefail

REGISTRY="${1:-}"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROD_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

ENV_FILE="${PROD_DIR}/.env.production"
if [[ ! -f "${ENV_FILE}" ]]; then
  cp "${PROD_DIR}/.env.production.example" "${ENV_FILE}"
fi

set -a
# shellcheck disable=SC1090
source "${ENV_FILE}"
set +a

if [[ -n "${REGISTRY}" ]]; then
  export IMAGE_REGISTRY="${REGISTRY}"
fi

STACK_NAME="${STACK_NAME_GATEWAY:-bgs_gateway}"

echo "=========================================================="
echo "Deploying Gateway Router Stack (${STACK_NAME})..."
echo "=========================================================="

# Build gateway image if not exists
if ! docker image inspect "${IMAGE_REGISTRY:-logistic_bgs}/gateway:latest" >/dev/null 2>&1; then
  echo "==> Gateway image not found locally, building..."
  docker build -t "${IMAGE_REGISTRY:-logistic_bgs}/gateway:latest" "${PROD_DIR}/gateway"
fi

cd "${PROD_DIR}"
docker stack deploy \
  --compose-file "${PROD_DIR}/docker-stack.gateway.yml" \
  "${STACK_NAME}"

echo "==> Gateway router deployed on port HTTP:${HTTP_PORT:-80} (HAProxy h2c & HTTP/1.1 enabled)."
