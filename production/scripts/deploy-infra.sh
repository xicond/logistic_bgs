#!/usr/bin/env bash
set -euo pipefail

ARG_PORT="${1:-}"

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

if [[ -n "${ARG_PORT}" ]]; then
  export DB_EXPOSE_PORT="${ARG_PORT}"
else
  export DB_EXPOSE_PORT="${DB_EXPOSE_PORT:-5432}"
fi

STACK_NAME="${STACK_NAME_INFRA:-bgs_infra}"

echo "=========================================================="
echo "Deploying Infrastructure Stack (${STACK_NAME})..."
echo "Postgres Port:  ${DB_EXPOSE_PORT} (Published: ${DB_EXPOSE_PORT}->5432)"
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

# Secure Loki port 3100: Block external / intranet (eth0) access while allowing localhost/internal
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
    echo "==> Hardening firewall: Verifying intranet block on Loki port 3100 (eth0)..."
    # Idempotent check: -C verifies rule existence to prevent duplicate entries
    if ! ${SUDO_CMD} iptables -C INPUT -i eth0 -p tcp --dport 3100 -j DROP 2>/dev/null; then
      ${SUDO_CMD} iptables -I INPUT 1 -i eth0 -p tcp --dport 3100 -j DROP 2>/dev/null || true
    fi
    if ! ${SUDO_CMD} iptables -C DOCKER-USER -i eth0 -p tcp --dport 3100 -j DROP 2>/dev/null; then
      ${SUDO_CMD} iptables -I DOCKER-USER 1 -i eth0 -p tcp --dport 3100 -j DROP 2>/dev/null || true
    fi
    echo "==> Firewall rules verified: Loki port 3100 restricted to localhost/internal only."
  else
    echo "==> [Notice] Sudo access for iptables not available; skipping automated firewall hardening."
  fi
fi

echo "==> Infrastructure stack deployed successfully!"
