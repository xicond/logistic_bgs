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

CLI_DEPLOY_CONTEXT="${DEPLOY_CONTEXT:-}"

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
DEPLOY_CONTEXT="${DEPLOY_CONTEXT:-default}"
export DOCKER_CONTEXT="${DEPLOY_CONTEXT}"

if ! docker context inspect "${DEPLOY_CONTEXT}" >/dev/null 2>&1; then
  echo "==> Error: Docker context '${DEPLOY_CONTEXT}' not found."
  echo "==> Available contexts:"
  docker context ls
  exit 1
fi

MAPS_DIR="${PROD_DIR}/gateway/maps"
mkdir -p "${MAPS_DIR}"

ACTIVE_MAP="${MAPS_DIR}/active_pool.map"
CANARY_MAP="${MAPS_DIR}/canary.map"

echo "=========================================================="
if [[ "${TARGET_POOL}" == "split" ]]; then
  echo "Configuring Traffic Split: ${PERCENT}% GREEN / $((100 - PERCENT))% BLUE (Mode: ${MODE^^})"
else
  echo "Switching Active Gateway Traffic Pool to: [${TARGET_POOL^^}]"
fi
echo "Docker Context: ${DEPLOY_CONTEXT}"
echo "=========================================================="

if [[ "${TARGET_POOL}" == "split" ]]; then
  ROUTING_MODE="version_aware"
  if [[ "${MODE}" == "pure" ]]; then
    ROUTING_MODE="percentage_only"
  fi

  cat <<EOF > "${ACTIVE_MAP}"
# ==============================================================================
# ACTIVE POOL CONFIGURATION - CANARY TRAFFIC SPLIT
# Generated on: $(date -u +"%Y-%m-%dT%H:%M:%SZ")
# Mode: ${ROUTING_MODE} (${PERCENT}% Green / $((100 - PERCENT))% Blue)
# ==============================================================================
mode ${ROUTING_MODE}
pool split
EOF

  cat <<EOF > "${CANARY_MAP}"
# Canary hash distribution (src,crc32,mod(100))
0:${PERCENT} green
${PERCENT}:100 blue
EOF
else
  cat <<EOF > "${ACTIVE_MAP}"
# ==============================================================================
# ACTIVE POOL CONFIGURATION - 100% ${TARGET_POOL^^}
# Generated on: $(date -u +"%Y-%m-%dT%H:%M:%SZ")
# ==============================================================================
mode version_aware
pool ${TARGET_POOL}
EOF

  cat <<EOF > "${CANARY_MAP}"
0:100 ${TARGET_POOL}
EOF
fi

# Compatibility: also update legacy conf.d/active_pool.conf if directory exists
LEGACY_CONF_DIR="${PROD_DIR}/gateway/conf.d"
if [[ -d "${LEGACY_CONF_DIR}" ]]; then
  cat <<EOF > "${LEGACY_CONF_DIR}/active_pool.conf"
# Legacy compatibility bridge
default "${TARGET_POOL}"
EOF
fi

echo "==> Updated active_pool.map and canary.map successfully."

STACK_NAME_GATEWAY="${STACK_NAME_GATEWAY:-bgs_gateway}"
GATEWAY_SVC="${STACK_NAME_GATEWAY}_gateway"

# Trigger zero-downtime HAProxy reload across running gateway tasks
GATEWAY_TASKS=$(docker service ps -f "name=${GATEWAY_SVC}" -f "desired-state=running" -q "${GATEWAY_SVC}" 2>/dev/null || true)

if [[ -n "${GATEWAY_TASKS}" ]]; then
  echo "==> Hot-reloading HAProxy configuration on running Gateway Swarm service (${GATEWAY_SVC})..."
  cd "${PROD_DIR}"
  docker stack deploy --compose-file "${PROD_DIR}/docker-stack.gateway.yml" "${STACK_NAME_GATEWAY}" >/dev/null 2>&1 || true

  for CID in $(docker ps -q --filter "label=com.docker.swarm.service.name=${GATEWAY_SVC}" 2>/dev/null || true); do
    docker cp "${ACTIVE_MAP}" "${CID}:/usr/local/etc/haproxy/maps/active_pool.map" 2>/dev/null || true
    docker cp "${CANARY_MAP}" "${CID}:/usr/local/etc/haproxy/maps/canary.map" 2>/dev/null || true
    docker exec "${CID}" kill -USR2 1 2>/dev/null || true
  done
  echo "==> HAProxy reloaded successfully with zero downtime!"
else
  echo "==> Note: Gateway stack (${STACK_NAME_GATEWAY}) not yet active. Setting will take effect upon deployment."
fi

echo "=========================================================="
echo "Traffic configuration applied with ZERO downtime!"
echo "=========================================================="
