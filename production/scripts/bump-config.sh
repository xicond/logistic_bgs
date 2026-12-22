#!/usr/bin/env bash
set -euo pipefail

# Bump immutable Docker Swarm config version in stack YAML files.
# Usage:
#   ./production/scripts/bump-config.sh loki [--current]
#   ./production/scripts/bump-config.sh gateway [--current]

TARGET="${1:-}"
MODE="${2:-bump}"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROD_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

case "${TARGET}" in
  loki)
    STACK_FILE="${PROD_DIR}/docker-stack.infra.yml"
    CFG_PREFIX="loki_config_v"
    ;;
  gateway)
    STACK_FILE="${PROD_DIR}/docker-stack.gateway.yml"
    CFG_PREFIX="gateway_haproxy_cfg_v"
    ;;
  *)
    echo "Usage: $0 <loki|gateway> [--current]" >&2
    exit 1
    ;;
esac

if [[ ! -f "${STACK_FILE}" ]]; then
  echo "Error: stack file not found: ${STACK_FILE}" >&2
  exit 1
fi

CURRENT_CFG=$(grep -oE "${CFG_PREFIX}[0-9]+" "${STACK_FILE}" | head -n1 || true)
if [[ -z "${CURRENT_CFG}" ]]; then
  echo "Error: could not find config matching '${CFG_PREFIX}[0-9]+' in ${STACK_FILE}" >&2
  exit 1
fi

if [[ "${MODE}" == "--current" ]]; then
  echo "${CURRENT_CFG}"
  exit 0
fi

CURRENT_VER="${CURRENT_CFG#"${CFG_PREFIX}"}"
NEXT_VER=$((CURRENT_VER + 1))
NEXT_CFG="${CFG_PREFIX}${NEXT_VER}"

python3 - "${STACK_FILE}" "${CURRENT_CFG}" "${NEXT_CFG}" <<'PY'
import pathlib, sys

path = pathlib.Path(sys.argv[1])
old = sys.argv[2]
new = sys.argv[3]
content = path.read_text()
updated = content.replace(old, new)
if updated == content:
    sys.stderr.write(f"Error: failed to replace {old} -> {new} in {path}\n")
    sys.exit(1)
path.write_text(updated)
PY

echo "${NEXT_CFG}"
