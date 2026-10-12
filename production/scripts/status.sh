#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROD_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
MAP_FILE="${PROD_DIR}/gateway/maps/active_pool.map"
CANARY_FILE="${PROD_DIR}/gateway/maps/canary.map"

echo "=========================================================="
echo "LOGISTIC BGS - DOCKER SWARM DEPLOYMENT STATUS"
echo "=========================================================="

echo -n "==> Active Gateway Pool: "
if grep -q '^pool green' "${MAP_FILE}" 2>/dev/null; then
  echo "GREEN (100% of new/standard traffic)"
elif grep -q '^pool blue' "${MAP_FILE}" 2>/dev/null; then
  echo "BLUE (100% of new/standard traffic)"
elif grep -q '^pool split' "${MAP_FILE}" 2>/dev/null; then
  SPLIT_GREEN=$(grep -E '^[0-9]+:[0-9]+ green' "${CANARY_FILE}" 2>/dev/null | cut -d':' -f2 | awk '{print $1}' || echo "50")
  echo "CANARY SPLIT (${SPLIT_GREEN}% Green / $((100 - SPLIT_GREEN))% Blue)"
else
  echo "UNKNOWN"
fi

echo ""
echo "==> Header & Cookie Version Routing Matrix:"
echo "    - Client Header X-Client-Version: 1.x -> Pinned to BLUE"
echo "    - Client Header X-Client-Version: 2.x -> Pinned to GREEN"
echo "    - Client Cookie client_version: 1.x   -> Pinned to BLUE"
echo "    - Client Cookie client_version: 2.x   -> Pinned to GREEN"
echo "    - Gateway Protocol: Port 80 (HTTP/1.1 & cleartext HTTP/2 h2c fallback)"
echo ""

echo "==> Swarm Stacks & Services:"
docker service ls --filter "name=bgs_" || echo "No bgs_ services currently active."

echo ""
echo "==> Detailed Replica & Task Overview:"
for STACK in bgs_gateway bgs_blue bgs_green bgs_infra; do
  SERVICES=$(docker service ls --filter "name=${STACK}" -q 2>/dev/null || true)
  if [[ -n "${SERVICES}" ]]; then
    echo "--- Stack: ${STACK} ---"
    # shellcheck disable=SC2086
    docker service ps ${SERVICES} --filter "desired-state=running" 2>/dev/null || true
  fi
done
echo "=========================================================="
