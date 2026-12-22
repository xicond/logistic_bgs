#!/usr/bin/env bash
set -euo pipefail

ARG1=""
ARG2=""
UPDATE_CONFIG="false"
APPLY_CONFIG="false"

for arg in "$@"; do
  case "${arg}" in
    --update-config) UPDATE_CONFIG="true" ;;
    --apply-config)  APPLY_CONFIG="true" ;;
    *)
      if [[ -z "${ARG1}" ]]; then
        ARG1="${arg}"
      elif [[ -z "${ARG2}" ]]; then
        ARG2="${arg}"
      fi
      ;;
  esac
done

CLI_ARG_PORT=""
REGISTRY=""
if [[ "${ARG1}" =~ ^[0-9]+$ ]]; then
  CLI_ARG_PORT="${ARG1}"
  REGISTRY="${ARG2}"
else
  REGISTRY="${ARG1}"
  if [[ "${ARG2}" =~ ^[0-9]+$ ]]; then
    CLI_ARG_PORT="${ARG2}"
  fi
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROD_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

# Load environment configuration (.env first, then .env.example fallback)
CLI_DEPLOY_CONTEXT="${DEPLOY_CONTEXT:-}"
CLI_STACK_NAME_GATEWAY="${STACK_NAME_GATEWAY:-}"
CLI_SWARM_NETWORK="${SWARM_NETWORK:-}"
CLI_HTTP_PORT="${HTTP_PORT:-}"
CLI_REPLICAS_GATEWAY="${REPLICAS_GATEWAY:-}"
CLI_IMAGE_REGISTRY="${IMAGE_REGISTRY:-}"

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
[[ -n "${CLI_STACK_NAME_GATEWAY}" ]] && STACK_NAME_GATEWAY="${CLI_STACK_NAME_GATEWAY}"
[[ -n "${CLI_SWARM_NETWORK}" ]] && SWARM_NETWORK="${CLI_SWARM_NETWORK}"
[[ -n "${CLI_HTTP_PORT}" ]] && HTTP_PORT="${CLI_HTTP_PORT}"
[[ -n "${CLI_ARG_PORT}" ]] && HTTP_PORT="${CLI_ARG_PORT}"
[[ -n "${CLI_REPLICAS_GATEWAY}" ]] && REPLICAS_GATEWAY="${CLI_REPLICAS_GATEWAY}"
[[ -n "${CLI_IMAGE_REGISTRY}" ]] && IMAGE_REGISTRY="${CLI_IMAGE_REGISTRY}"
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

# Config-only update path (--update-config or --apply-config)
if [[ "${UPDATE_CONFIG}" == "true" || "${APPLY_CONFIG}" == "true" ]]; then
  SWARM_SVC="${STACK_NAME}_gateway"
  if [[ "${UPDATE_CONFIG}" == "true" ]]; then
    CFG_NAME=$("${SCRIPT_DIR}/bump-config.sh" gateway)
    echo "==> Bumped Gateway HAProxy Swarm config version to ${CFG_NAME}."
  else
    CFG_NAME=$("${SCRIPT_DIR}/bump-config.sh" gateway --current)
  fi
  SWARM_CFG_NAME="${STACK_NAME}_${CFG_NAME}"
  if docker service inspect "${SWARM_SVC}" >/dev/null 2>&1; then
    if ! docker config inspect "${SWARM_CFG_NAME}" >/dev/null 2>&1; then
      echo "==> Creating Swarm config ${SWARM_CFG_NAME}..."
      docker config create "${SWARM_CFG_NAME}" "${PROD_DIR}/gateway/haproxy.cfg" >/dev/null
    fi
    OLD_CFGS=$(docker service inspect "${SWARM_SVC}" --format '{{range .Spec.TaskTemplate.ContainerSpec.Configs}}{{.ConfigName}} {{end}}' 2>/dev/null || true)
    UPDATE_ARGS=(--config-add "source=${SWARM_CFG_NAME},target=/usr/local/etc/haproxy/haproxy.cfg")
    for old_cfg in ${OLD_CFGS}; do
      if [[ "${old_cfg}" == "${STACK_NAME}_gateway_haproxy_cfg_v"* && "${old_cfg}" != "${SWARM_CFG_NAME}" ]]; then
        UPDATE_ARGS+=(--config-rm "${old_cfg}")
      fi
    done
    echo "==> Updating ${SWARM_SVC} config -> ${SWARM_CFG_NAME}..."
    docker service update "${UPDATE_ARGS[@]}" "${SWARM_SVC}"
    echo "==> Gateway HAProxy config successfully updated to ${SWARM_CFG_NAME}!"
    exit 0
  else
    echo "==> ${SWARM_SVC} not found in swarm. Falling back to full gateway stack deploy..."
  fi
fi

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
