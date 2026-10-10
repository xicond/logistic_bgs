#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROD_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

VERSION="${1:-}"

if [[ -z "${VERSION}" ]]; then
  echo "Usage: $0 <version> [registry]"
  echo "Example: $0 1.0.0"
  echo "Example: $0 1.0.0 myregistry.domain.com/logistic_bgs"
  exit 1
fi

REGISTRY="${2:-${IMAGE_REGISTRY:-logistic_bgs}}"

echo "=========================================================="
echo "Pushing Production Images to Registry for Version: ${VERSION}"
echo "Registry Prefix: ${REGISTRY}"
echo "=========================================================="

IMAGES=(
  "${REGISTRY}/auth:${VERSION}"
  "${REGISTRY}/auth-fasthttp:${VERSION}"
  "${REGISTRY}/server:${VERSION}"
  "${REGISTRY}/client:${VERSION}"
  "${REGISTRY}/gateway:latest"
  "${REGISTRY}/spa-go:${VERSION}"
  "${REGISTRY}/spa-go-fasthttp:${VERSION}"
)

for IMG in "${IMAGES[@]}"; do
  echo "==> Pushing ${IMG}..."
  docker push "${IMG}"
done

echo "=========================================================="
echo "Successfully pushed all images for v${VERSION} to ${REGISTRY}"
echo "=========================================================="
