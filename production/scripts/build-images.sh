#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROD_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
ROOT_DIR="$(cd "${PROD_DIR}/.." && pwd)"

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
  echo "Usage: $0 <version> [service] [registry] [--py]"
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
ARG4="${4:-}"

SERVICE="all"
REGISTRY="${IMAGE_REGISTRY:-logistic_bgs}"
WITH_PY=""

case "${ARG2}" in
  auth|auth-fasthttp|server|client|spa|spa-fasthttp|spa-go-fasthttp|gateway|all)
    SERVICE="${ARG2}"
    if [[ "${SERVICE}" == "spa" || "${SERVICE}" == "spa-fasthttp" || "${SERVICE}" == "spa-go-fasthttp" ]]; then
      SERVICE="client"
    fi
    if [[ -n "${ARG3}" && "${ARG3}" != "--py" && "${ARG3}" != "--with-py" ]]; then
      REGISTRY="${ARG3}"
      WITH_PY="${ARG4}"
    elif [[ "${ARG3}" == "--py" || "${ARG3}" == "--with-py" ]]; then
      WITH_PY="${ARG3}"
    fi
    ;;
  --py|--with-py)
    WITH_PY="${ARG2}"
    ;;
  *)
    if [[ -n "${ARG2}" ]]; then
      REGISTRY="${ARG2}"
      WITH_PY="${ARG3}"
    fi
    ;;
esac

AUTH_TARGET="auth-runtime"
SERVER_TARGET="server-runtime"
RUNTIME_DESC="Distroless Static Debian 12 (No Python)"

if [[ "${WITH_PY}" == "--py" || "${WITH_PY}" == "--with-py" || "${BUILD_PYTHON_RUNTIME:-false}" == "true" ]]; then
  AUTH_TARGET="auth-runtime-py"
  SERVER_TARGET="server-runtime-py"
  RUNTIME_DESC="Alpine 3.20 (With Python 3 & OCR)"
fi

echo "=========================================================="
echo "Building Production Image(s) for Version: ${VERSION}"
echo "Target Service:  ${SERVICE}"
echo "Registry Prefix: ${REGISTRY}"
echo "Runtime Flavor:  ${RUNTIME_DESC}"
echo "=========================================================="

build_auth() {
  echo "==> Building Auth Microservice (${AUTH_TARGET})..."
  docker build \
    -t "${REGISTRY}/auth:${VERSION}" \
    --target "${AUTH_TARGET}" \
    -f "${ROOT_DIR}/gin/Dockerfile" \
    "${ROOT_DIR}"
}

build_auth_fasthttp() {
  echo "==> Building Auth FastHTTP Microservice (auth-fasthttp-runtime)..."
  docker build \
    -t "${REGISTRY}/auth-fasthttp:${VERSION}" \
    --target "auth-fasthttp-runtime" \
    -f "${ROOT_DIR}/gin/Dockerfile" \
    "${ROOT_DIR}"
}

build_server() {
  echo "==> Building Server Microservice (${SERVER_TARGET})..."
  docker build \
    -t "${REGISTRY}/server:${VERSION}" \
    --target "${SERVER_TARGET}" \
    -f "${ROOT_DIR}/gin/Dockerfile" \
    "${ROOT_DIR}"
}

build_gateway() {
  echo "==> Building HAProxy Gateway Router..."
  docker build \
    -t "${REGISTRY}/gateway:latest" \
    -f "${PROD_DIR}/gateway/Dockerfile" \
    "${PROD_DIR}/gateway"
}

build_client() {
  echo "==> Building SPA Go FastHTTP Static Asset Server..."
  echo "    VITE_API_BASE_URL: ${VITE_API_BASE_URL:-${BASE_URL:-(default /)}}"
  docker build \
    -t "${REGISTRY}/spa-go-fasthttp:${VERSION}" \
    --build-arg APP_VERSION="${VERSION}" \
    --build-arg VITE_API_BASE_URL="${VITE_API_BASE_URL:-${BASE_URL:-}}" \
    --target runtime \
    -f "${ROOT_DIR}/gin/apps/spa-fasthttp/Dockerfile" \
    "${ROOT_DIR}"
}

case "${SERVICE}" in
  auth)
    build_auth
    ;;
  auth-fasthttp)
    build_auth_fasthttp
    ;;
  server)
    build_server
    ;;
  client)
    build_client
    ;;
  gateway)
    build_gateway
    ;;
  all)
    build_auth
    build_auth_fasthttp
    build_server
    build_gateway
    build_client
    ;;
  *)
    echo "Unknown service: ${SERVICE}"
    exit 1
    ;;
esac

echo "=========================================================="
echo "Build completed successfully for service [${SERVICE}] v${VERSION}!"
echo "=========================================================="
