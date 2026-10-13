#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROD_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
ROOT_DIR="$(cd "${PROD_DIR}/.." && pwd)"

VERSION="${1:-}"

if [[ -z "${VERSION}" ]]; then
  echo "Usage: $0 <version> [registry] [--py]"
  echo "Example: $0 1.0.0"
  echo "Example: $0 1.0.0 logistic_bgs --py   # Builds with Python 3 + Alpine runtime"
  exit 1
fi

REGISTRY="${2:-${IMAGE_REGISTRY:-logistic_bgs}}"
WITH_PY="${3:-}"

AUTH_TARGET="auth-runtime"
SERVER_TARGET="server-runtime"
RUNTIME_DESC="Distroless Static Debian 12 (No Python)"

if [[ "${WITH_PY}" == "--py" || "${WITH_PY}" == "--with-py" || "${BUILD_PYTHON_RUNTIME:-false}" == "true" ]]; then
  AUTH_TARGET="auth-runtime-py"
  SERVER_TARGET="server-runtime-py"
  RUNTIME_DESC="Alpine 3.20 (With Python 3 & OCR)"
fi

echo "=========================================================="
echo "Building Production Images for Version: ${VERSION}"
echo "Registry Prefix: ${REGISTRY}"
echo "Runtime Flavor:  ${RUNTIME_DESC}"
echo "=========================================================="

echo "==> [1/7] Building Auth Microservice (${AUTH_TARGET})..."
docker build \
  -t "${REGISTRY}/auth:${VERSION}" \
  --target "${AUTH_TARGET}" \
  -f "${ROOT_DIR}/gin/Dockerfile" \
  "${ROOT_DIR}"

echo "==> [2/7] Building Auth FastHTTP Microservice (auth-fasthttp-runtime)..."
docker build \
  -t "${REGISTRY}/auth-fasthttp:${VERSION}" \
  --target "auth-fasthttp-runtime" \
  -f "${ROOT_DIR}/gin/Dockerfile" \
  "${ROOT_DIR}"

echo "==> [3/7] Building Server Microservice (${SERVER_TARGET})..."
docker build \
  -t "${REGISTRY}/server:${VERSION}" \
  --target "${SERVER_TARGET}" \
  -f "${ROOT_DIR}/gin/Dockerfile" \
  "${ROOT_DIR}"

# echo "==> [4/7] Building Vue SPA & PWA Client (runtime)..."
# docker build \
#   -t "${REGISTRY}/client:${VERSION}" \
#   --build-arg APP_VERSION="${VERSION}" \
#   --target runtime \
#   -f "${ROOT_DIR}/vue/Dockerfile" \
#   "${ROOT_DIR}/vue"

echo "==> [5/7] Building HAProxy Gateway Router..."
docker build \
  -t "${REGISTRY}/gateway:latest" \
  -f "${PROD_DIR}/gateway/Dockerfile" \
  "${PROD_DIR}/gateway"

# echo "==> [6/7] Building SPA Go Static Asset Server..."
# docker build \
#   -t "${REGISTRY}/spa-go:${VERSION}" \
#   --build-arg APP_VERSION="${VERSION}" \
#   --target runtime \
#   -f "${ROOT_DIR}/gin/apps/spa/Dockerfile" \
#   "${ROOT_DIR}"

echo "==> [7/7] Building SPA Go FastHTTP Static Asset Server..."
docker build \
  -t "${REGISTRY}/spa-go-fasthttp:${VERSION}" \
  --build-arg APP_VERSION="${VERSION}" \
  --target runtime \
  -f "${ROOT_DIR}/gin/apps/spa-fasthttp/Dockerfile" \
  "${ROOT_DIR}"

echo "=========================================================="
echo "Successfully built and tagged all images for v${VERSION} (${RUNTIME_DESC}):"
echo " - ${REGISTRY}/auth:${VERSION}"
echo " - ${REGISTRY}/auth-fasthttp:${VERSION}"
echo " - ${REGISTRY}/server:${VERSION}"
echo " - ${REGISTRY}/client:${VERSION}"
echo " - ${REGISTRY}/gateway:latest"
echo " - ${REGISTRY}/spa-go:${VERSION}"
echo " - ${REGISTRY}/spa-go-fasthttp:${VERSION}"
echo "=========================================================="
