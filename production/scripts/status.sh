#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROD_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

CLI_DEPLOY_CONTEXT="${DEPLOY_CONTEXT:-}"
CLI_STACK_NAME_BLUE="${STACK_NAME_BLUE:-}"
CLI_STACK_NAME_GREEN="${STACK_NAME_GREEN:-}"
CLI_STACK_NAME_GATEWAY="${STACK_NAME_GATEWAY:-}"
CLI_STACK_NAME_INFRA="${STACK_NAME_INFRA:-}"

load_env_file() {
  local target_file="$1"
  if [[ -f "${target_file}" ]]; then
    set -a
    # shellcheck disable=SC1090
    source <(grep -v '^[[:space:]]*#' "${target_file}" | grep -v '^[[:space:]]*$' | tr -d '\r')
    set +a
  fi
}

# Load environment configuration (ENV_FILE first if set, then .env, then .env.example fallback)
if [[ -n "${ENV_FILE:-}" && -f "${ENV_FILE}" ]]; then
  load_env_file "${ENV_FILE}"
elif [[ -f "${PROD_DIR}/.env" ]]; then
  load_env_file "${PROD_DIR}/.env"
elif [[ -f "${PROD_DIR}/.env.example" ]]; then
  load_env_file "${PROD_DIR}/.env.example"
fi

if [[ -n "${CLI_DEPLOY_CONTEXT}" ]]; then
  DEPLOY_CONTEXT="${CLI_DEPLOY_CONTEXT}"
fi
[[ -n "${CLI_STACK_NAME_BLUE}" ]] && STACK_NAME_BLUE="${CLI_STACK_NAME_BLUE}"
[[ -n "${CLI_STACK_NAME_GREEN}" ]] && STACK_NAME_GREEN="${CLI_STACK_NAME_GREEN}"
[[ -n "${CLI_STACK_NAME_GATEWAY}" ]] && STACK_NAME_GATEWAY="${CLI_STACK_NAME_GATEWAY}"
[[ -n "${CLI_STACK_NAME_INFRA}" ]] && STACK_NAME_INFRA="${CLI_STACK_NAME_INFRA}"
DEPLOY_CONTEXT="${DEPLOY_CONTEXT:-default}"
export DOCKER_CONTEXT="${DEPLOY_CONTEXT}"

if ! docker context inspect "${DEPLOY_CONTEXT}" >/dev/null 2>&1; then
  echo "==> Error: Docker context '${DEPLOY_CONTEXT}' not found."
  echo "==> Available contexts:"
  docker context ls
  exit 1
fi

MAP_FILE="${PROD_DIR}/gateway/maps/active_pool.map"
CANARY_FILE="${PROD_DIR}/gateway/maps/canary.map"

echo "=========================================================="
echo "LOGISTIC BGS - DOCKER SWARM DEPLOYMENT STATUS"
echo "Docker Context: ${DEPLOY_CONTEXT}"
echo "=========================================================="

echo -n "==> Active Gateway Pool: "
if grep -q '^pool green' "${MAP_FILE}" 2>/dev/null; then
  echo "GREEN (100% of new/standard traffic)"
elif grep -q '^pool blue' "${MAP_FILE}" 2>/dev/null; then
  echo "BLUE (100% of new/standard traffic)"
elif grep -q '^pool split' "${MAP_FILE}" 2>/dev/null; then
  SPLIT_GREEN=$(grep -E '^[0-9]+:[0-9]+ green' "${CANARY_FILE}" 2>/dev/null | cut -d':' -f2 | awk '{print $1}' || echo "50")
  echo "CANARY SPLIT (${SPLIT_GREEN}% Green / $((100 - SPLIT_GREEN))% Blue)"
else
  echo "UNKNOWN"
fi

echo ""
echo "==> Header & Cookie Version Routing Matrix:"
echo "    - Client Header X-Client-Version: 1.x -> Pinned to BLUE"
echo "    - Client Header X-Client-Version: 2.x -> Pinned to GREEN"
echo "    - Client Cookie client_version: 1.x   -> Pinned to BLUE"
echo "    - Client Cookie client_version: 2.x   -> Pinned to GREEN"
echo "    - Gateway Protocol: Port 80 (HTTP/1.1 & cleartext HTTP/2 h2c fallback)"
echo ""

echo "==> Swarm Stacks & Services:"
docker service ls || echo "No services currently active."

echo ""
echo "==> Detailed Replica & Task Overview:"
for STACK in "${STACK_NAME_GATEWAY:-bgs_gateway}" "${STACK_NAME_BLUE:-bgs_blue}" "${STACK_NAME_GREEN:-bgs_green}" "${STACK_NAME_INFRA:-bgs_infra}"; do
  SERVICES=$(docker service ls --filter "name=${STACK}" -q 2>/dev/null || true)
  if [[ -n "${SERVICES}" ]]; then
    echo "--- Stack: ${STACK} ---"
    # shellcheck disable=SC2086
    docker service ps ${SERVICES} --filter "desired-state=running" 2>/dev/null || true
  fi
done
echo "=========================================================="
