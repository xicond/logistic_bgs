#!/usr/bin/env bash
set -euo pipefail

# Logistic BGS - Build, Push, and Sequential Staging -> Production Release Script
# Usage:
#   ./production/release.sh                    # defaults: version=0.0.0.1, service=server, color=blue
#   ./production/release.sh server             # build, push, deploy server (v0.0.0.1, blue)
#   ./production/release.sh worker gateway     # build, push, deploy non-color worker & gateway (latest)
#   ./production/release.sh --deploy-only gateway
#   ./production/release.sh --skip-health gateway
#   ./production/release.sh loki --update-config
#   ./production/release.sh gateway --update-config
#   ./production/release.sh auth auth-fasthttp server
#   ./production/release.sh server worker gateway
#   VERSION=0.0.0.2 COLOR=green ./production/release.sh server

PROD_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEPLOY_SH="${PROD_DIR}/deploy.sh"
STAGING_ENV="${PROD_DIR}/env/staging/.env"
PROD_ENV="${PROD_DIR}/env/production/.env"

CLI_IMAGE_REGISTRY="${IMAGE_REGISTRY:-}"

load_env_file() {
  local env_file="$1"
  if [[ -f "${env_file}" ]]; then
    set -a
    # shellcheck disable=SC1090
    source <(grep -v '^[[:space:]]*#' "${env_file}" | grep -v '^[[:space:]]*$' | tr -d '\r')
    set +a
  fi
}

if [[ -f "${PROD_DIR}/.env" ]]; then
  load_env_file "${PROD_DIR}/.env"
elif [[ -f "${PROD_DIR}/.env.example" ]]; then
  load_env_file "${PROD_DIR}/.env.example"
fi

[[ -n "${CLI_IMAGE_REGISTRY}" ]] && IMAGE_REGISTRY="${CLI_IMAGE_REGISTRY}"

VERSION="${VERSION:-0.0.0.1}"
VERSION_WORKER="${VERSION_WORKER:-latest}"
VERSION_GATEWAY="${VERSION_GATEWAY:-latest}"
COLOR="${COLOR:-blue}"
REGISTRY="${IMAGE_REGISTRY:-registry.brinks.co.id/bgs-billing}"
PING_STAGING_URL="${PING_STAGING_URL:-https://dev.api.bgs.brinks.co.id/api/ping}"
PING_PROD_URL="${PING_PROD_URL:-https://api.bgs.brinks.co.id/api/ping}"
DEPLOY_ONLY="${DEPLOY_ONLY:-false}"
UPDATE_CONFIG="${UPDATE_CONFIG:-false}"
SKIP_HEALTH="${SKIP_HEALTH:-false}"

export DOCKER_BUILD_CONTEXT="${DOCKER_BUILD_CONTEXT:-kiri}"
export DOCKER_PUSH_CONTEXT="${DOCKER_PUSH_CONTEXT:-${DOCKER_BUILD_CONTEXT}}"

SERVICES=()
for arg in "$@"; do
  case "${arg}" in
    --deploy-only)
      DEPLOY_ONLY="true"
      ;;
    --update-config)
      UPDATE_CONFIG="true"
      ;;
    --skip-health)
      SKIP_HEALTH="true"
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

needs_build_push() {
  case "$1" in
    auth|auth-fasthttp|server|client|worker|gateway) return 0 ;;
    *) return 1 ;;
  esac
}

validate_services() {
  for svc in "${SERVICES[@]}"; do
    case "${svc}" in
      auth|auth-fasthttp|server|client|worker|postgres|redis|loki|grafana|infra|gateway) ;;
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
  local ping_url="$3"

  echo "=========================================================="
  echo "==> Deploying [${SERVICES[*]}] to ${label}..."
  echo "=========================================================="

  (
    load_env "${env_file}"
    [[ -n "${CLI_IMAGE_REGISTRY}" ]] && IMAGE_REGISTRY="${CLI_IMAGE_REGISTRY}"
    REGISTRY="${IMAGE_REGISTRY:-${REGISTRY}}"
    for svc in "${SERVICES[@]}"; do
      local svc_ver
      svc_ver="$(service_version "${svc}")"
      case "${svc}" in
        worker)
          "${DEPLOY_SH}" infra worker "${REGISTRY}" "${svc_ver}"
          ;;
        postgres|redis|grafana)
          "${DEPLOY_SH}" infra "${svc}"
          ;;
        loki)
          if [[ "${UPDATE_CONFIG}" == "true" ]]; then
            "${DEPLOY_SH}" infra loki --apply-config
          else
            "${DEPLOY_SH}" infra "${svc}"
          fi
          ;;
        infra)
          "${DEPLOY_SH}" infra
          ;;
        gateway)
          if [[ "${UPDATE_CONFIG}" == "true" ]]; then
            "${DEPLOY_SH}" gateway --apply-config
          else
            "${DEPLOY_SH}" gateway "${REGISTRY}"
          fi
          ;;
        auth|auth-fasthttp|server|client)
          "${DEPLOY_SH}" "${COLOR}" "${svc_ver}" "${svc}" "${REGISTRY}"
          ;;
      esac
    done

    if [[ "${SKIP_HEALTH}" == "true" ]]; then
      echo "==> Skipping ${label} health check (--skip-health)"
    else
      echo "==> Verifying ${label} health: ${ping_url}"
      curl -fsS -m 10 "${ping_url}"
      echo ""
    fi
  )
}

validate_services

echo "=========================================================="
echo "Release:     ${SERVICES[*]} (color=${COLOR}, app=${VERSION}, worker=${VERSION_WORKER}, gateway=${VERSION_GATEWAY})"
echo "Registry:    ${REGISTRY}"
echo "Context:     build=${DOCKER_BUILD_CONTEXT}, push=${DOCKER_PUSH_CONTEXT}"
echo "Deploy-only: ${DEPLOY_ONLY}"
echo "=========================================================="

if [[ "${UPDATE_CONFIG}" == "true" ]]; then
  for svc in "${SERVICES[@]}"; do
    case "${svc}" in
      loki|gateway)
        BUMPED_CFG=$("${PROD_DIR}/scripts/bump-config.sh" "${svc}")
        echo "==> Bumped ${svc} Swarm config version to ${BUMPED_CFG}."
        ;;
      *)
        echo "Error: --update-config is only supported for 'loki' and 'gateway' (got '${svc}')." >&2
        exit 1
        ;;
    esac
  done
  echo "==> Skipping build & push (--update-config enabled)."
elif [[ "${DEPLOY_ONLY}" != "true" ]]; then
  for svc in "${SERVICES[@]}"; do
    if needs_build_push "${svc}"; then
      "${DEPLOY_SH}" build "$(service_version "${svc}")" "${svc}" "${REGISTRY}"
    else
      echo "==> Skipping build for upstream/infra target '${svc}'."
    fi
  done

  for svc in "${SERVICES[@]}"; do
    if needs_build_push "${svc}"; then
      "${DEPLOY_SH}" push "$(service_version "${svc}")" "${svc}" "${REGISTRY}"
    else
      echo "==> Skipping push for upstream/infra target '${svc}'."
    fi
  done
else
  echo "==> Skipping build & push (--deploy-only enabled)."
fi

deploy_target "STAGING" "${STAGING_ENV}" "${PING_STAGING_URL}"
deploy_target "PRODUCTION" "${PROD_ENV}" "${PING_PROD_URL}"

echo "=========================================================="
echo "Release [${SERVICES[*]}] completed on STAGING & PRODUCTION!"
echo "=========================================================="
