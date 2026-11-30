#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROD_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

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

if [[ -n "${ENV_FILE:-}" && -f "${ENV_FILE}" ]]; then
  load_env_file "${ENV_FILE}"
elif [[ -f "${PROD_DIR}/.env" ]]; then
  load_env_file "${PROD_DIR}/.env"
elif [[ -f "${PROD_DIR}/.env.example" ]]; then
  load_env_file "${PROD_DIR}/.env.example"
fi

[[ -n "${CLI_IMAGE_REGISTRY}" ]] && IMAGE_REGISTRY="${CLI_IMAGE_REGISTRY}"

# Force docker CLI to use default context for push (bypasses non-default contexts like Kiri for insecure registry compatibility)
export DOCKER_CONTEXT="${DOCKER_PUSH_CONTEXT:-${DOCKER_BUILD_CONTEXT:-default}}"

ARG1="${1:-}"
ARG2="${2:-}"
ARG3="${3:-}"

SERVICE="all"
VERSION=""
REGISTRY="${IMAGE_REGISTRY:-logistic_bgs}"

is_service_name() {
  case "$1" in
    auth|auth-fasthttp|server|client|spa|spa-fasthttp|spa-go-fasthttp|worker|gateway|all) return 0 ;;
    *) return 1 ;;
  esac
}

normalize_service_name() {
  case "$1" in
    spa|spa-fasthttp|spa-go-fasthttp) echo "client" ;;
    *) echo "$1" ;;
  esac
}

is_registry_string() {
  [[ "$1" =~ [/:] ]] || [[ "$1" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+ ]]
}

if [[ -z "${ARG1}" ]]; then
  echo "Usage: $0 <version> [service] [registry]"
  echo "   or: $0 <service> [registry] [version]"
  echo "Services: auth | auth-fasthttp | server | client | worker | gateway | all (default)"
  echo "Examples:"
  echo "  $0 1.0.0"
  echo "  $0 worker 10.228.72.4:5000/brinks"
  echo "  $0 1.0.0 worker 10.228.72.4:5000/brinks"
  echo "  $0 gateway 10.228.72.4:5000/brinks"
  echo "  $0 1.0.0 all 10.228.72.4:5000/brinks"
  exit 1
elif is_service_name "${ARG1}"; then
  # Format: push <service> [registry|version] [version|registry]
  SERVICE=$(normalize_service_name "${ARG1}")
  if is_registry_string "${ARG2}"; then
    REGISTRY="${ARG2}"
    if [[ -n "${ARG3}" ]]; then
      VERSION="${ARG3}"
    fi
  elif [[ -n "${ARG2}" ]]; then
    VERSION="${ARG2}"
    if [[ -n "${ARG3}" ]]; then
      REGISTRY="${ARG3}"
    fi
  fi
else
  # Format: push <version> [service] [registry]
  VERSION="${ARG1}"
  if is_service_name "${ARG2}"; then
    SERVICE=$(normalize_service_name "${ARG2}")
    if [[ -n "${ARG3}" ]]; then
      REGISTRY="${ARG3}"
    fi
  elif [[ -n "${ARG2}" ]]; then
    REGISTRY="${ARG2}"
  fi
fi

if [[ -z "${VERSION}" ]]; then
  VERSION="latest"
fi

echo "=========================================================="
echo "Pushing Production Image(s) to Registry for Version: ${VERSION}"
echo "Target Service:  ${SERVICE}"
echo "Registry Prefix: ${REGISTRY}"
echo "Docker Context:  ${DOCKER_CONTEXT}"
echo "=========================================================="

push_one() {
  local img="$1"
  if docker image inspect "${img}" >/dev/null 2>&1; then
    echo "==> Pushing ${img}..."
    docker push "${img}"
  else
    echo "==> Skipping ${img} (image not found locally)"
  fi
}

case "${SERVICE}" in
  auth)
    push_one "${REGISTRY}/auth:${VERSION}"
    ;;
  auth-fasthttp)
    push_one "${REGISTRY}/auth-fasthttp:${VERSION}"
    ;;
  server)
    push_one "${REGISTRY}/server:${VERSION}"
    ;;
  client)
    push_one "${REGISTRY}/spa-go-fasthttp:${VERSION}"
    ;;
  worker)
    push_one "${REGISTRY}/worker:${VERSION}"
    if [[ -n "${VERSION}" && "${VERSION}" != "latest" ]]; then
      push_one "${REGISTRY}/worker:latest"
    fi
    ;;
  gateway)
    push_one "${REGISTRY}/gateway:latest"
    if [[ -n "${VERSION}" && "${VERSION}" != "latest" ]]; then
      push_one "${REGISTRY}/gateway:${VERSION}"
    fi
    ;;
  all)
    push_one "${REGISTRY}/auth:${VERSION}"
    push_one "${REGISTRY}/auth-fasthttp:${VERSION}"
    push_one "${REGISTRY}/server:${VERSION}"
    push_one "${REGISTRY}/worker:${VERSION}"
    push_one "${REGISTRY}/spa-go-fasthttp:${VERSION}"
    push_one "${REGISTRY}/gateway:latest"
    ;;
  *)
    echo "Unknown service: ${SERVICE}"
    exit 1
    ;;
esac

echo "=========================================================="
echo "Push completed for service [${SERVICE}] v${VERSION} to ${REGISTRY}"
echo "=========================================================="
