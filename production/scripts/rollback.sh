#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROD_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

CLI_DEPLOY_CONTEXT="${DEPLOY_CONTEXT:-}"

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

MAP_FILE="${PROD_DIR}/gateway/maps/active_pool.map"

echo "=========================================================="
echo "Initiating Emergency / Instant Traffic Rollback"
echo "Docker Context: ${DEPLOY_CONTEXT}"
echo "=========================================================="

CURRENT_POOL="green"
if grep -q '^pool green' "${MAP_FILE}" 2>/dev/null; then
  CURRENT_POOL="green"
  ROLLBACK_TARGET="blue"
elif grep -q '^pool blue' "${MAP_FILE}" 2>/dev/null; then
  CURRENT_POOL="blue"
  ROLLBACK_TARGET="green"
else
  CURRENT_POOL="canary"
  ROLLBACK_TARGET="blue"
fi

echo "==> Current active pool detected as: ${CURRENT_POOL}"
echo "==> Reverting active traffic back to: [${ROLLBACK_TARGET^^}]..."

"${SCRIPT_DIR}/switch-traffic.sh" "${ROLLBACK_TARGET}"

echo "==> Rollback successfully executed!"
