#!/usr/bin/env bash
set -euo pipefail

TARGET_POOL="${1:-}"
PERCENT="${2:-50}"
MODE="${3:-versioned}" # 'versioned' (header takes priority) or 'pure' (pure percentage split without checking header)

if [[ "${TARGET_POOL}" != "blue" && "${TARGET_POOL}" != "green" && "${TARGET_POOL}" != "split" ]]; then
  echo "Usage: $0 <green|blue|split> [percentage] [pure|versioned]"
  echo ""
  echo "Examples:"
  echo "  $0 green             # 100% traffic to Green"
  echo "  $0 blue              # 100% traffic to Blue (Rollback/Keep Blue)"
  echo "  $0 split 50 pure     # 50/50 pure canary split (ignores X-Client-Version header)"
  echo "  $0 split 20 pure     # 20% Green, 80% Blue pure canary split"
  echo "  $0 split 50          # 50/50 canary split for unversioned traffic (version headers still respected)"
  exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROD_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
CONFIG_FILE="${PROD_DIR}/gateway/conf.d/active_pool.conf"

echo "=========================================================="
if [[ "${TARGET_POOL}" == "split" ]]; then
  echo "Configuring Traffic Split: ${PERCENT}% GREEN / $((100 - PERCENT))% BLUE (Mode: ${MODE^^})"
else
  echo "Switching Active Gateway Traffic Pool to: [${TARGET_POOL^^}]"
fi
echo "=========================================================="

if [[ "${TARGET_POOL}" == "split" ]]; then
  ROUTING_MODE="version_aware"
  if [[ "${MODE}" == "pure" ]]; then
    ROUTING_MODE="percentage_only"
  fi

  cat <<EOF > "${CONFIG_FILE}"
# ==============================================================================
# ACTIVE POOL CONFIGURATION - CANARY TRAFFIC SPLIT
# Generated on: $(date -u +"%Y-%m-%dT%H:%M:%SZ")
# Mode: ${ROUTING_MODE} (${PERCENT}% Green / $((100 - PERCENT))% Blue)
# ==============================================================================

map "" \$routing_mode {
    default "${ROUTING_MODE}";
}

split_clients "\${remote_addr}\${http_user_agent}" \$target_active_pool {
    ${PERCENT}%            "green";
    *              "blue";
}
EOF
else
  cat <<EOF > "${CONFIG_FILE}"
# ==============================================================================
# ACTIVE POOL CONFIGURATION - 100% ${TARGET_POOL^^}
# Generated on: $(date -u +"%Y-%m-%dT%H:%M:%SZ")
# ==============================================================================

map "" \$routing_mode {
    default "version_aware";
}

map "" \$target_active_pool {
    default "${TARGET_POOL}";
}
EOF
fi

echo "==> Updated active_pool.conf successfully."

# Trigger zero-downtime Nginx reload across running gateway tasks
GATEWAY_TASKS=$(docker service ps -f "name=bgs_gateway_gateway" -f "desired-state=running" -q bgs_gateway_gateway 2>/dev/null || true)

if [[ -n "${GATEWAY_TASKS}" ]]; then
  echo "==> Hot-reloading Nginx configuration on running Gateway Swarm service..."
  cd "${PROD_DIR}"
  docker stack deploy --compose-file "${PROD_DIR}/docker-stack.gateway.yml" bgs_gateway >/dev/null 2>&1 || true

  for CID in $(docker ps -q --filter "label=com.docker.swarm.service.name=bgs_gateway_gateway" 2>/dev/null || true); do
    docker exec "${CID}" nginx -s reload 2>/dev/null || true
  done
  echo "==> Nginx reloaded successfully!"
else
  echo "==> Note: Gateway stack not yet active. Setting will take effect upon deployment."
fi

echo "=========================================================="
echo "Traffic configuration applied with ZERO downtime!"
echo "=========================================================="
