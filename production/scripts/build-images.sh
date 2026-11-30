#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROD_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
ROOT_DIR="$(cd "${PROD_DIR}/.." && pwd)"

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

# Force docker CLI to use default context for build and compilation (bypasses non-default contexts like Kiri for insecure registry compatibility)
export DOCKER_CONTEXT="${DOCKER_BUILD_CONTEXT:-default}"

ARG1="${1:-}"
ARG2="${2:-}"
ARG3="${3:-}"
ARG4="${4:-}"

SERVICE="all"
VERSION=""
REGISTRY="${IMAGE_REGISTRY:-logistic_bgs}"
WITH_PY=""

# Check for flags in all args
for arg in "${ARG1}" "${ARG2}" "${ARG3}" "${ARG4}"; do
  if [[ "${arg}" == "--py" || "${arg}" == "--with-py" ]]; then
    WITH_PY="${arg}"
  fi
done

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
  echo "Usage: $0 <version> [service] [registry] [--py]"
  echo "   or: $0 <service> [registry] [version] [--py]"
  echo "Services: auth | auth-fasthttp | server | client | worker | gateway | all (default)"
  echo "Examples:"
  echo "  $0 1.0.0"
  echo "  $0 worker 10.228.72.4:5000/brinks"
  echo "  $0 1.0.0 worker 10.228.72.4:5000/brinks"
  echo "  $0 gateway 10.228.72.4:5000/brinks"
  echo "  $0 1.0.0 all 10.228.72.4:5000/brinks"
  exit 1
elif is_service_name "${ARG1}"; then
  # Format: build <service> [registry|version] [version|registry]
  SERVICE=$(normalize_service_name "${ARG1}")
  if is_registry_string "${ARG2}"; then
    REGISTRY="${ARG2}"
    if [[ -n "${ARG3}" && "${ARG3}" != "--py" && "${ARG3}" != "--with-py" ]]; then
      VERSION="${ARG3}"
    fi
  elif [[ -n "${ARG2}" && "${ARG2}" != "--py" && "${ARG2}" != "--with-py" ]]; then
    VERSION="${ARG2}"
    if [[ -n "${ARG3}" && "${ARG3}" != "--py" && "${ARG3}" != "--with-py" ]]; then
      REGISTRY="${ARG3}"
    fi
  fi
else
  # Format: build <version> [service] [registry]
  VERSION="${ARG1}"
  if is_service_name "${ARG2}"; then
    SERVICE=$(normalize_service_name "${ARG2}")
    if [[ -n "${ARG3}" && "${ARG3}" != "--py" && "${ARG3}" != "--with-py" ]]; then
      REGISTRY="${ARG3}"
    fi
  elif [[ -n "${ARG2}" && "${ARG2}" != "--py" && "${ARG2}" != "--with-py" ]]; then
    REGISTRY="${ARG2}"
  fi
fi

if [[ -z "${VERSION}" ]]; then
  VERSION="latest"
fi

AUTH_TARGET="auth-runtime"
SERVER_TARGET="server-runtime"
RUNTIME_DESC="Distroless Static Debian 13 (No Python)"

if [[ "${WITH_PY}" == "--py" || "${WITH_PY}" == "--with-py" || "${BUILD_PYTHON_RUNTIME:-false}" == "true" ]]; then
  AUTH_TARGET="auth-runtime-py"
  SERVER_TARGET="server-runtime-py"
  RUNTIME_DESC="Alpine 3.20 (With Python 3 & OCR)"
fi

echo "=========================================================="
echo "Building Production Image(s) for Version: ${VERSION}"
echo "Target Service:  ${SERVICE}"
echo "Registry Prefix: ${REGISTRY}"
echo "Docker Context:  ${DOCKER_CONTEXT}"
echo "Runtime Flavor:  ${RUNTIME_DESC}"
echo "=========================================================="

COMPILED_ALL=false

compile_go() {
  local target="${1:-all}"
  if [[ "${COMPILED_ALL}" == "true" ]]; then
    return 0
  fi

  # Ensure shared cache volumes exist idempotently
  docker volume create go-compiler-cache >/dev/null 2>&1 || true
  docker volume create go-modules-cache >/dev/null 2>&1 || true

  echo "==> Compiling Go binary for [${target}] using Docker Compose (mounted go-compiler-cache & go-modules-cache)..."
  case "${target}" in
    auth)
      docker compose -f "${ROOT_DIR}/docker-compose.yml" run --rm -T compiler \
        sh -c "mkdir -p dist && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags='-w -s' -o dist/auth ./apps/auth"
      ;;
    auth-fasthttp)
      docker compose -f "${ROOT_DIR}/docker-compose.yml" run --rm -T compiler \
        sh -c "mkdir -p dist && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags='-w -s' -o dist/auth-fasthttp ./apps/auth-fasthttp"
      ;;
    server)
      docker compose -f "${ROOT_DIR}/docker-compose.yml" run --rm -T compiler \
        sh -c "mkdir -p dist && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags='-w -s' -o dist/server ./apps/server"
      ;;
    client|spa-fasthttp)
      docker compose -f "${ROOT_DIR}/docker-compose.yml" run --rm -T compiler \
        sh -c "mkdir -p dist && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags='-w -s' -o dist/spa-fasthttp ./apps/spa-fasthttp"
      ;;
    worker)
      docker compose -f "${ROOT_DIR}/docker-compose.yml" run --rm -T compiler \
        sh -c "mkdir -p dist && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags='-w -s' -o dist/worker ./apps/worker"
      ;;
    all)
      docker compose -f "${ROOT_DIR}/docker-compose.yml" run --rm -T compiler
      COMPILED_ALL=true
      ;;
    *)
      echo "Unknown Go compile target: ${target}"
      exit 1
      ;;
  esac
}

ensure_healthcheck() {
  if [[ ! -f "${ROOT_DIR}/healthcheck/dist/healthcheck" ]]; then
    echo "==> Healthcheck binary not found. Compiling via Docker Compose..."
    docker compose -f "${ROOT_DIR}/docker-compose.yml" run --rm -T compile_healthcheck
  fi
}

build_auth() {
  ensure_healthcheck
  compile_go "auth"
  echo "==> Building Auth Microservice (${AUTH_TARGET})..."
  docker build \
    -t "${REGISTRY}/auth:${VERSION}" \
    --target "${AUTH_TARGET}" \
    -f "${ROOT_DIR}/gin/Dockerfile" \
    "${ROOT_DIR}"
}

build_auth_fasthttp() {
  ensure_healthcheck
  compile_go "auth-fasthttp"
  echo "==> Building Auth FastHTTP Microservice (auth-fasthttp-runtime)..."
  docker build \
    -t "${REGISTRY}/auth-fasthttp:${VERSION}" \
    --target "auth-fasthttp-runtime" \
    -f "${ROOT_DIR}/gin/Dockerfile" \
    "${ROOT_DIR}"
}

build_server() {
  ensure_healthcheck
  compile_go "server"
  echo "==> Building Server Microservice (${SERVER_TARGET})..."
  docker build \
    -t "${REGISTRY}/server:${VERSION}" \
    --target "${SERVER_TARGET}" \
    -f "${ROOT_DIR}/gin/Dockerfile" \
    "${ROOT_DIR}"
}

build_worker() {
  ensure_healthcheck
  compile_go "worker"
  echo "==> Building Worker Microservice (worker-runtime)..."
  docker build \
    -t "${REGISTRY}/worker:${VERSION}" \
    --target "worker-runtime" \
    -f "${ROOT_DIR}/gin/Dockerfile" \
    "${ROOT_DIR}"

  if [[ -n "${VERSION}" && "${VERSION}" != "latest" ]]; then
    docker tag "${REGISTRY}/worker:${VERSION}" "${REGISTRY}/worker:latest"
  fi
}

build_gateway() {
  ensure_healthcheck
  rm -f "${PROD_DIR}/gateway/healthcheck"
  cp -f "${ROOT_DIR}/healthcheck/dist/healthcheck" "${PROD_DIR}/gateway/healthcheck"
  echo "==> Building HAProxy Gateway Router (dhi.io/haproxy:3)..."
  docker build \
    -t "${REGISTRY}/gateway:latest" \
    -f "${PROD_DIR}/gateway/Dockerfile" \
    "${PROD_DIR}/gateway"

  if [[ -n "${VERSION}" && "${VERSION}" != "latest" ]]; then
    docker tag "${REGISTRY}/gateway:latest" "${REGISTRY}/gateway:${VERSION}"
  fi
}

build_client() {
  ensure_healthcheck
  compile_go "client"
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
  worker)
    build_worker
    ;;
  gateway)
    build_gateway
    ;;
  all)
    ensure_healthcheck
    compile_go "all"
    build_auth
    build_auth_fasthttp
    build_server
    build_worker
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
