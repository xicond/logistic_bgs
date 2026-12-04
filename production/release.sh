#!/usr/bin/env bash
set -euo pipefail

# Logistic BGS - Build, Push, and Sequential Staging -> Production Release Script
# Usage:
#   ./production/release.sh                    # defaults: version=0.0.0.1, service=server, color=blue
#   ./production/release.sh server             # build, push, deploy server (v0.0.0.1, blue)
#   ./production/release.sh worker gateway     # build, push, deploy non-color worker & gateway (latest)
#   ./production/release.sh --deploy-only gateway
#   ./production/release.sh auth auth-fasthttp server
#   ./production/release.sh server worker gateway
#   VERSION=0.0.0.2 COLOR=green ./production/release.sh server

PROD_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEPLOY_SH="${PROD_DIR}/deploy.sh"
STAGING_ENV="${PROD_DIR}/env/staging/.env"
PROD_ENV="${PROD_DIR}/env/production/.env"

VERSION="${VERSION:-0.0.0.1}"
VERSION_WORKER="${VERSION_WORKER:-latest}"
VERSION_GATEWAY="${VERSION_GATEWAY:-latest}"
COLOR="${COLOR:-blue}"
REGISTRY="${IMAGE_REGISTRY:-10.228.72.4:5000/brinks}"
PING_HOST="${PING_HOST:-10.228.73.54}"
DEPLOY_ONLY="${DEPLOY_ONLY:-false}"

export DOCKER_BUILD_CONTEXT="${DOCKER_BUILD_CONTEXT:-desktop-linux}"
export DOCKER_PUSH_CONTEXT="${DOCKER_PUSH_CONTEXT:-${DOCKER_BUILD_CONTEXT}}"

SERVICES=()
for arg in "$@"; do
  case "${arg}" in
    --deploy-only)
      DEPLOY_ONLY="true"
      ;;
    *)
      SERVICES+=("${arg}")
      ;;
  esac
done

if [[ "${#SERVICES[@]}" -eq 0 ]]; then
  SERVICES=("server")
fi

service_version() {
  case "$1" in
    worker) echo "${VERSION_WORKER}" ;;
    gateway) echo "${VERSION_GATEWAY}" ;;
    postgres|redis|loki|grafana|infra) echo "latest" ;;
    *) echo "${VERSION}" ;;
  esac
}

validate_services() {
  for svc in "${SERVICES[@]}"; do
    case "${svc}" in
      auth|auth-fasthttp|server|client|spa|spa-fasthttp|spa-go-fasthttp|worker|postgres|redis|loki|grafana|infra|gateway) ;;
      *)
        echo "Error: unknown service '${svc}'. Valid: auth, auth-fasthttp, server, client, worker, postgres, redis, loki, grafana, infra, gateway" >&2
        exit 1
        ;;
    esac
  done
}

load_env() {
  local env_file="$1"
  if [[ ! -f "${env_file}" ]]; then
    echo "Error: env file not found: ${env_file}" >&2
    exit 1
  fi
  set -a
  # shellcheck disable=SC1090
  source <(grep -v '^[[:space:]]*#' "${env_file}" | grep -v '^[[:space:]]*$' | tr -d '\r')
  set +a
  export ENV_FILE="${env_file}"
}

deploy_target() {
  local label="$1"
  local env_file="$2"
  local default_port="$3"

  echo "=========================================================="
  echo "==> Deploying [${SERVICES[*]}] to ${label}..."
  echo "=========================================================="

  (
    load_env "${env_file}"
    for svc in "${SERVICES[@]}"; do
      local svc_ver
      svc_ver="$(service_version "${svc}")"
      case "${svc}" in
        worker)
          "${DEPLOY_SH}" infra worker "${REGISTRY}" "${svc_ver}"
          ;;
        postgres|redis|loki|grafana)
          "${DEPLOY_SH}" infra "${svc}"
          ;;
        infra)
          "${DEPLOY_SH}" infra
          ;;
        gateway)
          "${DEPLOY_SH}" gateway "${REGISTRY}"
          ;;
        auth|auth-fasthttp|server|client|spa|spa-fasthttp|spa-go-fasthttp)
          "${DEPLOY_SH}" "${COLOR}" "${svc_ver}" "${svc}" "${REGISTRY}"
          ;;
      esac
    done

    local port="${HTTP_PORT:-${default_port}}"
    echo "==> Verifying ${label} health: http://${PING_HOST}:${port}/api/ping"
    curl -fsS -m 10 "http://${PING_HOST}:${port}/api/ping"
    echo ""
  )
}

validate_services

echo "=========================================================="
echo "Release:     ${SERVICES[*]} (color=${COLOR}, app=${VERSION}, worker=${VERSION_WORKER}, gateway=${VERSION_GATEWAY})"
echo "Registry:    ${REGISTRY}"
echo "Context:     build=${DOCKER_BUILD_CONTEXT}, push=${DOCKER_PUSH_CONTEXT}"
echo "Deploy-only: ${DEPLOY_ONLY}"
echo "=========================================================="

if [[ "${DEPLOY_ONLY}" != "true" ]]; then
  for svc in "${SERVICES[@]}"; do
    "${DEPLOY_SH}" build "$(service_version "${svc}")" "${svc}" "${REGISTRY}"
  done

  for svc in "${SERVICES[@]}"; do
    "${DEPLOY_SH}" push "$(service_version "${svc}")" "${svc}" "${REGISTRY}"
  done
else
  echo "==> Skipping build & push (--deploy-only enabled)."
fi

deploy_target "STAGING" "${STAGING_ENV}" "8085"
deploy_target "PRODUCTION" "${PROD_ENV}" "8080"

echo "=========================================================="
echo "Release [${SERVICES[*]}] completed on STAGING & PRODUCTION!"
echo "=========================================================="
