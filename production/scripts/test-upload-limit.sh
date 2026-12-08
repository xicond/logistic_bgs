#!/usr/bin/env bash
# ==============================================================================
# Script: test-upload-limit.sh
# Purpose: Test and detect HTTP 413 (Payload Too Large) limits on reverse proxies
#          and gateway routers (e.g. Nginx, HAProxy, Cloudflare), with detailed
#          latency metrics in milliseconds (Connected, Server Wait, Download, Total).
# Usage:
#   ./test-upload-limit.sh [TARGET_URL] [SIZES_IN_MB...]
# Examples:
#   ./test-upload-limit.sh
#   ./test-upload-limit.sh https://dev.api.bgs.brinks.co.id/api/v1/quotations/import
#   ./test-upload-limit.sh https://dev.api.bgs.brinks.co.id/api/v1/quotations/import 1 2 5 10 50 60
# ==============================================================================

set -euo pipefail

# ANSI Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
BOLD='\033[1m'
NC='\033[0m' # No Color

TARGET_URL="${1:-https://dev.api.bgs.brinks.co.id/api/v1/quotations/import}"
USER_AGENT="Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"
shift 1 2>/dev/null || true

# Default sizes in MB if none specified
if [[ $# -gt 0 ]]; then
  SIZES=("$@")
else
  SIZES=(0.5 1 2 5 10 20 50 55 60)
fi

echo -e "${BOLD}${CYAN}======================================================================================================${NC}"
echo -e "${BOLD}${CYAN}   HTTP 413 Body Size & Detailed Latency Breakdown (Connected, Server Wait, Download in ms)           ${NC}"
echo -e "${BOLD}${CYAN}======================================================================================================${NC}"
echo -e "${BOLD}Target Endpoint :${NC} ${TARGET_URL}"
echo -e "${BOLD}Payload Sizes   :${NC} ${SIZES[*]} MB"
echo -e "${BOLD}Date / Time     :${NC} $(date)"
echo -e "------------------------------------------------------------------------------------------------------"

# Check dependencies
if ! command -v curl >/dev/null 2>&1; then
  echo -e "${RED}Error: 'curl' command is required.${NC}"
  exit 1
fi

generate_payload() {
  local mb="$1"
  local bytes
  # Calculate bytes using awk for floating-point support (e.g. 0.5 MB)
  bytes=$(awk -v m="$mb" 'BEGIN { printf "%.0f", m * 1024 * 1024 }')

  if command -v python3 >/dev/null 2>&1; then
    python3 -c "import sys; sys.stdout.buffer.write(b'X' * ${bytes})"
  else
    # Fallback to dd
    local count
    count=$(awk -v m="$mb" 'BEGIN { printf "%.0f", m * 1024 }')
    dd if=/dev/zero bs=1024 count="${count}" 2>/dev/null
  fi
}

printf "${BOLD}%-12s | %-6s | %-14s | %-14s | %-13s | %-11s | %-24s${NC}\n" \
  "PAYLOAD SIZE" "HTTP" "CONNECTED (ms)" "SRV WAIT (ms)" "DOWNLOAD (ms)" "TOTAL (ms)" "STATUS & DIAGNOSIS"
echo "-------------+--------+----------------+----------------+---------------+-------------+-----------------------"

FIRST_BLOCKED=""

for SIZE_MB in "${SIZES[@]}"; do
  TMP_HDR=$(mktemp)
  TMP_BODY=$(mktemp)

  # Perform curl upload using streaming stdin and extract precise latency metrics
  CURL_OUT=$(generate_payload "${SIZE_MB}" | curl -k -s -S \
    -A "${USER_AGENT}" \
    -X POST \
    -H "Authorization: Bearer probe_test_token" \
    -H "Content-Type: application/octet-stream" \
    -D "${TMP_HDR}" \
    -o "${TMP_BODY}" \
    -w "%{http_code}|%{time_connect}|%{time_appconnect}|%{time_pretransfer}|%{time_starttransfer}|%{time_total}" \
    --max-time 120 \
    --data-binary @- \
    "${TARGET_URL}" 2>/dev/null || echo "000|0|0|0|0|0")

  # Parse timing values
  IFS='|' read -r HTTP_CODE TIME_CONN TIME_APPCONN TIME_PRE TIME_START TIME_TOTAL <<< "${CURL_OUT}"

  # Calculate latencies in ms using awk
  read -r CONN_MS WAIT_MS DOWN_MS TOTAL_MS <<< $(awk \
    -v c="$TIME_CONN" \
    -v a="$TIME_APPCONN" \
    -v p="$TIME_PRE" \
    -v s="$TIME_START" \
    -v t="$TIME_TOTAL" '
    BEGIN {
      conn = (a > 0 ? a : c) * 1000.0;
      wait = (s >= p && p > 0 ? (s - p) : s) * 1000.0;
      down = (t >= s && s > 0 ? (t - s) : 0) * 1000.0;
      total = t * 1000.0;
      printf "%.1f %.1f %.1f %.1f", conn, wait, down, total;
    }')

  SERVER_NAME=$(grep -i "^server:" "${TMP_HDR}" | head -n 1 | awk -F': ' '{print $2}' | tr -d '\r' || echo "Unknown")

  DIAGNOSIS=""
  COLOR=""

  if [[ "${HTTP_CODE}" == "413" ]]; then
    COLOR="${RED}"
    DIAGNOSIS="BLOCKED by 413 (${SERVER_NAME})"
    if [[ -z "${FIRST_BLOCKED}" ]]; then
      FIRST_BLOCKED="${SIZE_MB}"
    fi
  elif [[ "${HTTP_CODE}" == "000" ]]; then
    COLOR="${YELLOW}"
    DIAGNOSIS="TIMEOUT / CONNECTION RESET"
  elif [[ "${HTTP_CODE}" =~ ^(200|201|204|400|401|404|422)$ ]]; then
    COLOR="${GREEN}"
    DIAGNOSIS="PASSED Gateway (code: ${HTTP_CODE})"
  else
    COLOR="${CYAN}"
    DIAGNOSIS="HTTP ${HTTP_CODE} (${SERVER_NAME})"
  fi

  printf "${BOLD}%-10s MB${NC} | ${COLOR}%-6s${NC} | %-11s ms | %-11s ms | %-10s ms | %-8s ms | ${COLOR}%-24s${NC}\n" \
    "${SIZE_MB}" "${HTTP_CODE}" "${CONN_MS}" "${WAIT_MS}" "${DOWN_MS}" "${TOTAL_MS}" "${DIAGNOSIS}"

  rm -f "${TMP_HDR}" "${TMP_BODY}"
done

echo "------------------------------------------------------------------------------------------------------"

if [[ -n "${FIRST_BLOCKED}" ]]; then
  echo -e "${BOLD}${YELLOW}Summary:${NC} Gateway body limit is enforced starting at ${BOLD}${RED}${FIRST_BLOCKED} MB${NC}."
else
  echo -e "${BOLD}${GREEN}Summary:${NC} All tested payload sizes passed without encountering HTTP 413!"
fi

echo -e "${BOLD}${CYAN}======================================================================================================${NC}"
