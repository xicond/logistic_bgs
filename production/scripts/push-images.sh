#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROD_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

ENV_FILE="${PROD_DIR}/.env.production"
if [[ -f "${ENV_FILE}" ]]; then
  # shellcheck disable=SC1090
  source "${ENV_FILE}"
elif [[ -f "${PROD_DIR}/.env.production.example" ]]; then
  # shellcheck disable=SC1090
  source "${PROD_DIR}/.env.production.example"
fi

VERSION="${1:-}"

if [[ -z "${VERSION}" ]]; then
  echo "Usage: $0 <version> [service] [registry]"
  echo "Services: auth | auth-fasthttp | server | client | gateway | all (default)"
  echo "Examples:"
  echo "  $0 1.0.0"
  echo "  $0 1.0.0 server"
  echo "  $0 1.0.0 server registry.gitlab.com/xicond-group/brinks"
  echo "  $0 1.0.0 all registry.gitlab.com/xicond-group/brinks"
  exit 1
fi

ARG2="${2:-}"
ARG3="${3:-}"

SERVICE="all"
REGISTRY="${IMAGE_REGISTRY:-logistic_bgs}"

case "${ARG2}" in
  auth|auth-fasthttp|server|client|spa|spa-fasthttp|spa-go-fasthttp|gateway|all)
    SERVICE="${ARG2}"
    if [[ "${SERVICE}" == "spa" || "${SERVICE}" == "spa-fasthttp" || "${SERVICE}" == "spa-go-fasthttp" ]]; then
      SERVICE="client"
    fi
    if [[ -n "${ARG3}" ]]; then
      REGISTRY="${ARG3}"
    fi
    ;;
  *)
    if [[ -n "${ARG2}" ]]; then
      REGISTRY="${ARG2}"
    fi
    ;;
esac

echo "=========================================================="
echo "Pushing Production Image(s) to Registry for Version: ${VERSION}"
echo "Target Service:  ${SERVICE}"
echo "Registry Prefix: ${REGISTRY}"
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
  gateway)
    push_one "${REGISTRY}/gateway:latest"
    ;;
  all)
    push_one "${REGISTRY}/auth:${VERSION}"
    push_one "${REGISTRY}/auth-fasthttp:${VERSION}"
    push_one "${REGISTRY}/server:${VERSION}"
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
