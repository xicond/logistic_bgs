#!/usr/bin/env bash
set -euo pipefail

ARG1="${1:-}"
ARG2="${2:-}"

REGISTRY=""
if [[ "${ARG1}" =~ ^[0-9]+$ ]]; then
  HTTP_PORT="${ARG1}"
  REGISTRY="${ARG2}"
else
  REGISTRY="${ARG1}"
  if [[ "${ARG2}" =~ ^[0-9]+$ ]]; then
    HTTP_PORT="${ARG2}"
  fi
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROD_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

# Load environment configuration (.env first, then .env.example fallback)
CLI_DEPLOY_CONTEXT="${DEPLOY_CONTEXT:-}"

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

if [[ -n "${CLI_DEPLOY_CONTEXT}" ]]; then
  DEPLOY_CONTEXT="${CLI_DEPLOY_CONTEXT}"
fi
DEPLOY_CONTEXT="${DEPLOY_CONTEXT:-default}"
export DOCKER_CONTEXT="${DEPLOY_CONTEXT}"

if ! docker context inspect "${DEPLOY_CONTEXT}" >/dev/null 2>&1; then
  echo "==> Error: Docker context '${DEPLOY_CONTEXT}' not found."
  echo "==> Available contexts:"
  docker context ls
  exit 1
fi

if [[ -n "${REGISTRY}" ]]; then
  export IMAGE_REGISTRY="${REGISTRY}"
fi

STACK_NAME="${STACK_NAME_GATEWAY:-bgs_gateway}"
TARGET_PORT="${HTTP_PORT:-80}"
export HTTP_PORT="${TARGET_PORT}"

echo "=========================================================="
echo "Deploying Gateway Router Stack (${STACK_NAME})..."
echo "Docker Context: ${DEPLOY_CONTEXT}"
echo "Published Port: HTTP:${TARGET_PORT}"
echo "Registry:       ${IMAGE_REGISTRY:-logistic_bgs}"
echo "=========================================================="

# Build gateway image if not exists
if ! docker image inspect "${IMAGE_REGISTRY:-logistic_bgs}/gateway:latest" >/dev/null 2>&1; then
  echo "==> Gateway image not found locally, building..."
  if [[ -f "${SCRIPT_DIR}/build-images.sh" ]]; then
    "${SCRIPT_DIR}/build-images.sh" gateway "${IMAGE_REGISTRY:-logistic_bgs}"
  else
    docker build -t "${IMAGE_REGISTRY:-logistic_bgs}/gateway:latest" "${PROD_DIR}/gateway"
  fi
fi

# Detect if gateway is currently running with a different published port
CURRENT_PORT=$(docker service inspect "${STACK_NAME}_gateway" --format '{{range .Endpoint.Ports}}{{if eq .TargetPort 80}}{{.PublishedPort}}{{end}}{{end}}' 2>/dev/null || true)
if [[ -n "${CURRENT_PORT}" && "${CURRENT_PORT}" != "${TARGET_PORT}" ]]; then
  echo "==> Port change detected on gateway service (${CURRENT_PORT} -> ${TARGET_PORT})."
  echo "==> Removing existing gateway stack to release ingress port ${CURRENT_PORT}..."
  docker stack rm "${STACK_NAME}" || true
  sleep 4
fi

TARGET_REP="${REPLICAS_GATEWAY:-1}"

if [[ "${TARGET_REP}" -eq 0 ]]; then
  echo "==> REPLICAS_GATEWAY is 0. Scaling down/stopping gateway service..."
  if docker service inspect "${STACK_NAME}_gateway" >/dev/null 2>&1; then
    docker service scale "${STACK_NAME}_gateway=0"
    echo "==> Gateway service stopped (0 replicas)."
  else
    echo "==> Gateway service does not exist and replicas is 0. Nothing to start."
  fi
else
  cd "${PROD_DIR}"
  if ! docker stack deploy \
    --with-registry-auth \
    --compose-file "${PROD_DIR}/docker-stack.gateway.yml" \
    "${STACK_NAME}"; then
    echo "==> Notice: Config update rejected by Swarm (immutable config). Recreating gateway stack..."
    docker stack rm "${STACK_NAME}" || true
    sleep 4
    docker stack deploy \
      --with-registry-auth \
      --compose-file "${PROD_DIR}/docker-stack.gateway.yml" \
      "${STACK_NAME}"
  fi

  echo "==> Gateway router deployed on port HTTP:${HTTP_PORT:-80} (HAProxy h2c & HTTP/1.1 enabled, ${TARGET_REP} replicas)."
fi
