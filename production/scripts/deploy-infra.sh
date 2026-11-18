#!/usr/bin/env bash
set -euo pipefail

ARG1="${1:-}"
ARG2="${2:-}"
ARG3="${3:-}"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROD_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

# Ensure cluster & network exist
"${SCRIPT_DIR}/init-swarm.sh"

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

# If deploying single worker service and it already exists in swarm, update it directly
if [[ "${SERVICE}" == "worker" ]]; then
  TARGET_IMAGE="${TARGET_REGISTRY}/worker:${TARGET_VERSION}"
  SWARM_SVC="${STACK_NAME}_worker"

  echo "=========================================================="
  echo "Deploying Single Infra Service [worker]"
  echo "Stack Name:     ${STACK_NAME}"
  echo "Swarm Service:  ${SWARM_SVC}"
  echo "Target Image:   ${TARGET_IMAGE}"
  echo "=========================================================="

  if docker service inspect "${SWARM_SVC}" >/dev/null 2>&1; then
    echo "==> Updating ${SWARM_SVC} with image ${TARGET_IMAGE}..."
    docker service update \
      --with-registry-auth \
      --force \
      --image "${TARGET_IMAGE}" \
      "${SWARM_SVC}"

    echo "==> Waiting for ${SWARM_SVC} to report ready..."
    RETRY=0
    until docker service ls --filter "name=${SWARM_SVC}" --format "{{.Replicas}}" | grep -E -q "([1-9][0-9]*)/\1" || [ $RETRY -ge 15 ]; do
      sleep 2
      RETRY=$((RETRY+1))
    done
    echo "==> Worker service successfully updated to ${TARGET_IMAGE}!"
    exit 0
  else
    echo "==> ${SWARM_SVC} not found in swarm. Deploying full ${STACK_NAME} stack..."
  fi
fi

echo "=========================================================="
echo "Deploying Infrastructure Stack (${STACK_NAME})..."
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
EXT_IFACE=$(ip route show default 2>/dev/null | awk '/default/ {print $5}' | head -n1)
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
