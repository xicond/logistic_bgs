#!/usr/bin/env bash
set -euo pipefail

ARG1=""
ARG2=""
ARG3=""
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
      elif [[ -z "${ARG3}" ]]; then
        ARG3="${arg}"
      fi
      ;;
  esac
done

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROD_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

CLI_DEPLOY_CONTEXT="${DEPLOY_CONTEXT:-}"
CLI_STACK_NAME_INFRA="${STACK_NAME_INFRA:-}"
CLI_SWARM_NETWORK="${SWARM_NETWORK:-}"
CLI_DB_EXPOSE_PORT="${DB_EXPOSE_PORT:-}"
CLI_LOKI_PORT="${LOKI_PORT:-}"
CLI_ASYNCQMON_EXPOSE_PORT="${ASYNCQMON_EXPOSE_PORT:-}"
CLI_REPLICAS_LOKI="${REPLICAS_LOKI:-}"
CLI_REPLICAS_WORKER="${REPLICAS_WORKER:-}"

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

[[ -n "${CLI_STACK_NAME_INFRA}" ]] && export STACK_NAME_INFRA="${CLI_STACK_NAME_INFRA}"
[[ -n "${CLI_SWARM_NETWORK}" ]] && export SWARM_NETWORK="${CLI_SWARM_NETWORK}"
[[ -n "${CLI_DB_EXPOSE_PORT}" ]] && export DB_EXPOSE_PORT="${CLI_DB_EXPOSE_PORT}"
[[ -n "${CLI_LOKI_PORT}" ]] && export LOKI_PORT="${CLI_LOKI_PORT}"
[[ -n "${CLI_ASYNCQMON_EXPOSE_PORT}" ]] && export ASYNCQMON_EXPOSE_PORT="${CLI_ASYNCQMON_EXPOSE_PORT}"
[[ -n "${CLI_REPLICAS_LOKI}" ]] && export REPLICAS_LOKI="${CLI_REPLICAS_LOKI}"
[[ -n "${CLI_REPLICAS_WORKER}" ]] && export REPLICAS_WORKER="${CLI_REPLICAS_WORKER}"

if ! docker context inspect "${DEPLOY_CONTEXT}" >/dev/null 2>&1; then
  echo "==> Error: Docker context '${DEPLOY_CONTEXT}' not found."
  echo "==> Available contexts:"
  docker context ls
  exit 1
fi

# Ensure cluster & network exist
"${SCRIPT_DIR}/init-swarm.sh"

STACK_NAME="${STACK_NAME_INFRA:-bgs_infra}"

SERVICE="all"
ARG_PORT=""
TARGET_VERSION="latest"
TARGET_REGISTRY="${IMAGE_REGISTRY:-logistic_bgs}"

is_registry_string() {
  [[ "$1" =~ [/:] ]] || [[ "$1" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+ ]]
}

if [[ "${ARG1}" =~ ^[0-9]+$ ]]; then
  ARG_PORT="${ARG1}"
elif [[ "${ARG1}" == "worker" || "${ARG1}" == "postgres" || "${ARG1}" == "redis" || "${ARG1}" == "loki" || "${ARG1}" == "grafana" ]]; then
  SERVICE="${ARG1}"
  if is_registry_string "${ARG2}"; then
    TARGET_REGISTRY="${ARG2}"
    if [[ -n "${ARG3}" ]]; then TARGET_VERSION="${ARG3}"; fi
  elif [[ -n "${ARG2}" ]]; then
    TARGET_VERSION="${ARG2}"
    if [[ -n "${ARG3}" ]]; then TARGET_REGISTRY="${ARG3}"; fi
  fi
fi

if [[ -n "${ARG_PORT}" ]]; then
  export DB_EXPOSE_PORT="${ARG_PORT}"
else
  export DB_EXPOSE_PORT="${DB_EXPOSE_PORT:-5432}"
fi

export IMAGE_REGISTRY="${TARGET_REGISTRY}"
export IMAGE_TAG="${TARGET_VERSION}"

# If deploying a single infra service and it already exists in swarm, update it directly
if [[ "${SERVICE}" != "all" ]]; then
  case "${SERVICE}" in
    worker)   TARGET_IMAGE="${TARGET_REGISTRY}/worker:${TARGET_VERSION}" ;;
    postgres) TARGET_IMAGE="${POSTGRES_IMAGE:-postgres:19-alpine}" ;;
    redis)    TARGET_IMAGE="${REDIS_IMAGE:-redis:8-alpine}" ;;
    loki)     TARGET_IMAGE="${LOKI_IMAGE:-grafana/loki:latest}" ;;
    grafana)  TARGET_IMAGE="${GRAFANA_IMAGE:-grafana/grafana:latest-distroless-slim}" ;;
    *)
      echo "Unknown infra service: ${SERVICE}" >&2
      exit 1
      ;;
  esac
  SWARM_SVC="${STACK_NAME}_${SERVICE}"

  echo "=========================================================="
  echo "Deploying Single Infra Service [${SERVICE}]"
  echo "Docker Context: ${DEPLOY_CONTEXT}"
  echo "Stack Name:     ${STACK_NAME}"
  echo "Swarm Service:  ${SWARM_SVC}"
  echo "Target Image:   ${TARGET_IMAGE}"
  echo "=========================================================="

  if docker service inspect "${SWARM_SVC}" >/dev/null 2>&1; then
    if [[ "${UPDATE_CONFIG}" == "true" || "${APPLY_CONFIG}" == "true" ]]; then
      if [[ "${SERVICE}" != "loki" ]]; then
        echo "Error: --update-config/--apply-config in infra is currently supported for 'loki' only." >&2
        exit 1
      fi
      if [[ "${UPDATE_CONFIG}" == "true" ]]; then
        CFG_NAME=$("${SCRIPT_DIR}/bump-config.sh" loki)
        echo "==> Bumped Loki Swarm config version to ${CFG_NAME}."
      else
        CFG_NAME=$("${SCRIPT_DIR}/bump-config.sh" loki --current)
      fi
      SWARM_CFG_NAME="${STACK_NAME}_${CFG_NAME}"
      if ! docker config inspect "${SWARM_CFG_NAME}" >/dev/null 2>&1; then
        echo "==> Creating Swarm config ${SWARM_CFG_NAME}..."
        docker config create "${SWARM_CFG_NAME}" "${PROD_DIR}/loki/loki-config.yaml" >/dev/null
      fi
      OLD_CFGS=$(docker service inspect "${SWARM_SVC}" --format '{{range .Spec.TaskTemplate.ContainerSpec.Configs}}{{.ConfigName}} {{end}}' 2>/dev/null || true)
      UPDATE_ARGS=(--config-add "source=${SWARM_CFG_NAME},target=/etc/loki/loki-config.yaml")
      for old_cfg in ${OLD_CFGS}; do
        if [[ "${old_cfg}" == "${STACK_NAME}_loki_config_v"* && "${old_cfg}" != "${SWARM_CFG_NAME}" ]]; then
          UPDATE_ARGS+=(--config-rm "${old_cfg}")
        fi
      done
      echo "==> Updating ${SWARM_SVC} config -> ${SWARM_CFG_NAME}..."
      docker service update "${UPDATE_ARGS[@]}" "${SWARM_SVC}"
      echo "==> ${SERVICE} config successfully updated to ${SWARM_CFG_NAME}!"
      exit 0
    fi

    echo "==> Updating ${SWARM_SVC} with image ${TARGET_IMAGE}..."
    docker service update \
      --with-registry-auth \
      --force \
      --image "${TARGET_IMAGE}" \
      "${SWARM_SVC}"

    echo "==> Waiting for ${SWARM_SVC} to report ready..."
    RETRY=0
    until docker service ls --filter "name=^${SWARM_SVC}$" --format "{{.Replicas}}" | grep -E -q "([1-9][0-9]*)/\1" || [ $RETRY -ge 15 ]; do
      sleep 2
      RETRY=$((RETRY+1))
    done
    echo "==> ${SERVICE} service successfully updated to ${TARGET_IMAGE}!"
    exit 0
  else
    echo "==> ${SWARM_SVC} not found in swarm. Deploying full ${STACK_NAME} stack..."
  fi
fi

echo "=========================================================="
echo "Deploying Infrastructure Stack (${STACK_NAME})..."
echo "Docker Context: ${DEPLOY_CONTEXT}"
echo "Postgres Port:  ${DB_EXPOSE_PORT} (Published: ${DB_EXPOSE_PORT}->5432)"
echo "Worker Image:   ${TARGET_REGISTRY}/worker:${TARGET_VERSION}"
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
  --with-registry-auth \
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

if [[ "${REPLICAS_WORKER:-1}" -gt 0 ]]; then
  echo "==> Waiting for worker service to become ready..."
  RETRY=0
  until docker service ls --filter "name=${STACK_NAME}_worker" --format "{{.Replicas}}" | grep -E -q "([1-9][0-9]*)/\1" || [ $RETRY -ge 15 ]; do
    sleep 2
    RETRY=$((RETRY+1))
  done
  if docker service ls --filter "name=${STACK_NAME}_worker" --format "{{.Replicas}}" | grep -E -q "([1-9][0-9]*)/\1"; then
    echo "==> Worker service is running with Asynqmon on port ${ASYNCQMON_EXPOSE_PORT:-8088}!"
  else
    echo "==> [Notice] Worker service is starting in background."
  fi
fi

# Secure Loki port: Block external / intranet access while allowing localhost/internal
TARGET_LOKI_PORT="${LOKI_PORT:-3100}"
EXT_IFACE=""
if command -v ip >/dev/null 2>&1; then
  EXT_IFACE=$(ip route show default 2>/dev/null | awk '/default/ {print $5}' | head -n1 || echo "")
fi
EXT_IFACE="${EXT_IFACE:-eth0}"

if command -v iptables >/dev/null 2>&1; then
  SUDO_CMD=""
  CAN_RUN_IPTABLES=false

  if [ "$(id -u)" -eq 0 ]; then
    CAN_RUN_IPTABLES=true
  elif command -v sudo >/dev/null 2>&1; then
    # Check if sudo can run non-interactively (e.g. passwordless or cached credentials)
    if sudo -n true 2>/dev/null; then
      CAN_RUN_IPTABLES=true
      SUDO_CMD="sudo"
    elif [ -t 0 ]; then
      # Interactive terminal: prompt for sudo if available
      if sudo -v 2>/dev/null; then
        CAN_RUN_IPTABLES=true
        SUDO_CMD="sudo"
      fi
    fi
  fi

  if [ "${CAN_RUN_IPTABLES}" = "true" ]; then
    echo "==> Hardening firewall: Verifying intranet block on Loki port ${TARGET_LOKI_PORT} (${EXT_IFACE})..."
    # Idempotent check: -C verifies rule existence to prevent duplicate entries
    if ! ${SUDO_CMD} iptables -C INPUT -i "${EXT_IFACE}" -p tcp --dport "${TARGET_LOKI_PORT}" -j DROP 2>/dev/null; then
      ${SUDO_CMD} iptables -I INPUT 1 -i "${EXT_IFACE}" -p tcp --dport "${TARGET_LOKI_PORT}" -j DROP 2>/dev/null || true
    fi
    if ! ${SUDO_CMD} iptables -C DOCKER-USER -i "${EXT_IFACE}" -p tcp --dport "${TARGET_LOKI_PORT}" -j DROP 2>/dev/null; then
      ${SUDO_CMD} iptables -I DOCKER-USER 1 -i "${EXT_IFACE}" -p tcp --dport "${TARGET_LOKI_PORT}" -j DROP 2>/dev/null || true
    fi
    if command -v ip6tables >/dev/null 2>&1; then
      if ! ${SUDO_CMD} ip6tables -C INPUT -i "${EXT_IFACE}" -p tcp --dport "${TARGET_LOKI_PORT}" -j DROP 2>/dev/null; then
        ${SUDO_CMD} ip6tables -I INPUT 1 -i "${EXT_IFACE}" -p tcp --dport "${TARGET_LOKI_PORT}" -j DROP 2>/dev/null || true
      fi
    fi
    echo "==> Firewall rules verified: Loki port ${TARGET_LOKI_PORT} restricted to localhost/internal only."
  else
    echo "==> [Notice] Sudo access for iptables not available; skipping automated firewall hardening."
  fi
fi

echo "==> Infrastructure stack deployed successfully!"
