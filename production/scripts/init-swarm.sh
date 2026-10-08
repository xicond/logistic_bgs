#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROD_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

# Load environment configuration if available
if [[ -f "${PROD_DIR}/.env.production" ]]; then
  # shellcheck disable=SC1090,SC1091
  source "${PROD_DIR}/.env.production"
elif [[ -f "${PROD_DIR}/.env.production.example" ]]; then
  # shellcheck disable=SC1090,SC1091
  source "${PROD_DIR}/.env.production.example"
fi

NETWORK_NAME="${SWARM_NETWORK:-bgs-net}"

echo "=========================================================="
echo "Initializing Docker Swarm & Overlay Network"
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
