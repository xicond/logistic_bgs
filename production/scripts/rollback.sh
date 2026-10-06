#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROD_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
CONFIG_FILE="${PROD_DIR}/gateway/conf.d/active_pool.conf"

echo "=========================================================="
echo "Initiating Emergency / Instant Traffic Rollback"
echo "=========================================================="

CURRENT_POOL="green"
if grep -q 'default "green"' "${CONFIG_FILE}" 2>/dev/null; then
  CURRENT_POOL="green"
  ROLLBACK_TARGET="blue"
elif grep -q 'default "blue"' "${CONFIG_FILE}" 2>/dev/null; then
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
