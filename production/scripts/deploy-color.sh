#!/usr/bin/env bash
set -euo pipefail

COLOR="${1:-}"
VERSION="${2:-}"
REGISTRY="${3:-}"

if [[ "${COLOR}" != "blue" && "${COLOR}" != "green" ]]; then
  echo "Usage: $0 <blue|green> [version] [registry]"
  echo "Example: $0 blue 1.0.0 registry.gitlab.com/xicond-group/brinks"
  echo "Example: $0 green 2.0.0"
  exit 1
fi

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

# Override IMAGE_REGISTRY if passed as 3rd parameter
if [[ -n "${REGISTRY}" ]]; then
  export IMAGE_REGISTRY="${REGISTRY}"
fi

# Set version according to color
if [[ -n "${VERSION}" ]]; then
  if [[ "${COLOR}" == "blue" ]]; then
    export VERSION_BLUE="${VERSION}"
  else
    export VERSION_GREEN="${VERSION}"
  fi
fi

TARGET_VERSION="${VERSION:-}"
if [[ "${COLOR}" == "blue" && -z "${TARGET_VERSION}" ]]; then
  TARGET_VERSION="${VERSION_BLUE:-1.0.0}"
elif [[ "${COLOR}" == "green" && -z "${TARGET_VERSION}" ]]; then
  TARGET_VERSION="${VERSION_GREEN:-2.0.0}"
fi

STACK_NAME="bgs_${COLOR}"
COMPOSE_FILE="${PROD_DIR}/docker-stack.${COLOR}.yml"

echo "=========================================================="
echo "Deploying [${COLOR^^}] Microservices Stack"
echo "Stack: ${STACK_NAME}"
echo "Version: ${TARGET_VERSION}"
echo "Compose File: ${COMPOSE_FILE}"
echo "=========================================================="

cd "${PROD_DIR}"
docker stack deploy \
  --compose-file "${COMPOSE_FILE}" \
  "${STACK_NAME}"

echo "==> Verifying replica convergence for ${STACK_NAME}..."
SERVICES=("${STACK_NAME}_auth" "${STACK_NAME}_auth-fasthttp" "${STACK_NAME}_server")

for SVC in "${SERVICES[@]}"; do
  echo "==> Checking service ${SVC}..."
  RETRY=0
  MAX_RETRIES=20
  until docker service ls --filter "name=${SVC}" --format "{{.Replicas}}" | grep -E "^[1-9][0-9]*/[1-9][0-9]*" || [ $RETRY -ge $MAX_RETRIES ]; do
    sleep 3
    RETRY=$((RETRY+1))
  done
done

echo "=========================================================="
echo "Deployment of [${COLOR^^}] (v${TARGET_VERSION}) completed successfully!"
echo "You can now test this pool via header: X-Client-Version: ${TARGET_VERSION}"
echo "Or switch global traffic using: ./scripts/switch-traffic.sh ${COLOR}"
echo "=========================================================="
