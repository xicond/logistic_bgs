#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROD_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
CONFIG_FILE="${PROD_DIR}/gateway/conf.d/active_pool.conf"

echo "=========================================================="
echo "LOGISTIC BGS - DOCKER SWARM DEPLOYMENT STATUS"
echo "=========================================================="

echo -n "==> Active Gateway Pool: "
if grep -q 'default "green"' "${CONFIG_FILE}" 2>/dev/null; then
  echo "GREEN (100% of new/standard traffic)"
elif grep -q 'default "blue"' "${CONFIG_FILE}" 2>/dev/null; then
  echo "BLUE (100% of new/standard traffic)"
# shellcheck disable=SC2016
elif grep -q 'default $canary_pool' "${CONFIG_FILE}" 2>/dev/null; then
  echo "CANARY SPLIT (50% Blue / 50% Green)"
else
  echo "UNKNOWN"
fi

echo ""
echo "==> Header Version Routing Matrix:"
echo "    - Client Header X-Client-Version: 1.x -> Pinned to BLUE"
echo "    - Client Header X-Client-Version: 2.x -> Pinned to GREEN"
echo ""

echo "==> Swarm Stacks & Services:"
docker service ls --filter "name=bgs_" || echo "No bgs_ services currently active."

echo ""
echo "==> Detailed Replica & Task Overview:"
for STACK in bgs_gateway bgs_blue bgs_green bgs_infra; do
  SERVICES=$(docker service ls --filter "name=${STACK}" -q 2>/dev/null || true)
  if [[ -n "${SERVICES}" ]]; then
    echo "--- Stack: ${STACK} ---"
    docker service ps ${SERVICES[@]}" --filter "desired-state=running" 2>/dev/null || true
  fi
done
echo "=========================================================="
