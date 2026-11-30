#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROD_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

CLI_DEPLOY_CONTEXT="${DEPLOY_CONTEXT:-}"
CLI_SWARM_NETWORK="${SWARM_NETWORK:-}"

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
[[ -n "${CLI_SWARM_NETWORK}" ]] && SWARM_NETWORK="${CLI_SWARM_NETWORK}"
DEPLOY_CONTEXT="${DEPLOY_CONTEXT:-default}"
export DOCKER_CONTEXT="${DEPLOY_CONTEXT}"

NETWORK_NAME="${SWARM_NETWORK:-bgs-net}"

echo "=========================================================="
echo "Initializing Docker Swarm & Overlay Network"
echo "Docker Context: ${DEPLOY_CONTEXT}"
echo "=========================================================="

# Check if Docker Swarm is active
if ! docker info --format '{{.Swarm.LocalNodeState}}' | grep -qi "active"; then
  echo "==> Initializing Docker Swarm Manager on this node..."
  docker swarm init
else
  echo "==> Docker Swarm is already active."
fi

# Create overlay network if not exists
if ! docker network ls --format '{{.Name}}' | grep -q "^${NETWORK_NAME}$"; then
  echo "==> Creating attachable overlay network: ${NETWORK_NAME}..."
  docker network create --driver overlay --attachable "${NETWORK_NAME}"
  echo "==> Overlay network created successfully."
else
  echo "==> Overlay network '${NETWORK_NAME}' already exists."
fi

echo "==> Swarm cluster initialization complete!"
