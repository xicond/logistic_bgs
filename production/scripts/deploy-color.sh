#!/usr/bin/env bash
set -euo pipefail

COLOR="${1:-}"
ARG2="${2:-}"
ARG3="${3:-}"
ARG4="${4:-}"

if [[ "${COLOR}" != "blue" && "${COLOR}" != "green" ]]; then
  echo "Usage: $0 <blue|green> [version] [service] [registry]"
  echo "Services: auth | auth-fasthttp | server | client | all (default)"
  echo "Examples:"
  echo "  $0 blue 1.0.0"
  echo "  $0 blue 1.0.0 server"
  echo "  $0 blue 1.0.0 server registry.gitlab.com/xicond-group/brinks"
  echo "  $0 green 2.0.0"
  echo "  $0 green 2.0.0 auth-fasthttp"
  exit 1
fi

is_service() {
  case "$1" in
    auth|auth-fasthttp|server|client|spa|spa-fasthttp|spa-go-fasthttp|all) return 0 ;;
    *) return 1 ;;
  esac
}

normalize_service() {
  case "$1" in
    spa|spa-fasthttp|spa-go-fasthttp) echo "client" ;;
    *) echo "$1" ;;
  esac
}

SERVICE="all"
VERSION=""
REGISTRY=""

if is_service "${ARG2}"; then
  # Format: <color> <service> [version] [registry]
  SERVICE="$(normalize_service "${ARG2}")"
  VERSION="${ARG3}"
  REGISTRY="${ARG4}"
elif is_service "${ARG3}"; then
  # Format: <color> <version> <service> [registry]
  VERSION="${ARG2}"
  SERVICE="$(normalize_service "${ARG3}")"
  REGISTRY="${ARG4}"
else
  # Format: <color> [version] [registry]
  VERSION="${ARG2}"
  REGISTRY="${ARG3}"
  SERVICE="all"
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROD_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

CLI_DEPLOY_CONTEXT="${DEPLOY_CONTEXT:-}"
CLI_STACK_NAME_BLUE="${STACK_NAME_BLUE:-}"
CLI_STACK_NAME_GREEN="${STACK_NAME_GREEN:-}"
CLI_SWARM_NETWORK="${SWARM_NETWORK:-}"

load_env_file() {
  local target_file="$1"
  if [[ -f "${target_file}" ]]; then
    set -a
    # shellcheck disable=SC1090
    source <(grep -v '^[[:space:]]*#' "${target_file}" | grep -v '^[[:space:]]*$' | tr -d '\r')
    set +a
  fi
}

# Load environment configuration (ENV_FILE first if set, then .env, then .env.example fallback)
if [[ -n "${ENV_FILE:-}" && -f "${ENV_FILE}" ]]; then
  load_env_file "${ENV_FILE}"
elif [[ -f "${PROD_DIR}/.env" ]]; then
  load_env_file "${PROD_DIR}/.env"
elif [[ -f "${PROD_DIR}/.env.example" ]]; then
  load_env_file "${PROD_DIR}/.env.example"
fi

if [[ -n "${CLI_DEPLOY_CONTEXT}" ]]; then
  DEPLOY_CONTEXT="${CLI_DEPLOY_CONTEXT}"
fi
[[ -n "${CLI_STACK_NAME_BLUE}" ]] && STACK_NAME_BLUE="${CLI_STACK_NAME_BLUE}"
[[ -n "${CLI_STACK_NAME_GREEN}" ]] && STACK_NAME_GREEN="${CLI_STACK_NAME_GREEN}"
[[ -n "${CLI_SWARM_NETWORK}" ]] && SWARM_NETWORK="${CLI_SWARM_NETWORK}"
DEPLOY_CONTEXT="${DEPLOY_CONTEXT:-default}"
export DOCKER_CONTEXT="${DEPLOY_CONTEXT}"

if ! docker context inspect "${DEPLOY_CONTEXT}" >/dev/null 2>&1; then
  echo "==> Error: Docker context '${DEPLOY_CONTEXT}' not found."
  echo "==> Available contexts:"
  docker context ls
  exit 1
fi

# Override IMAGE_REGISTRY if passed
if [[ -n "${REGISTRY}" ]]; then
  export IMAGE_REGISTRY="${REGISTRY}"
fi

# Set version according to color
if [[ -n "${VERSION}" ]]; then
  if [[ "${COLOR}" == "blue" ]]; then
    export VERSION_BLUE="${VERSION}"
  else
    export VERSION_GREEN="${VERSION}"
  fi
fi

TARGET_VERSION="${VERSION:-}"
if [[ "${COLOR}" == "blue" && -z "${TARGET_VERSION}" ]]; then
  TARGET_VERSION="${VERSION_BLUE:-1.0.0}"
elif [[ "${COLOR}" == "green" && -z "${TARGET_VERSION}" ]]; then
  TARGET_VERSION="${VERSION_GREEN:-2.0.0}"
fi

export VERSION_AUTH="${VERSION_AUTH:-${TARGET_VERSION}}"
export VERSION_AUTH_FAST="${VERSION_AUTH_FAST:-${TARGET_VERSION}}"
export VERSION_SERVER="${VERSION_SERVER:-${TARGET_VERSION}}"
export VERSION_CLIENT="${VERSION_CLIENT:-${TARGET_VERSION}}"

if [[ "${COLOR}" == "blue" ]]; then
  STACK_NAME="${STACK_NAME_BLUE:-bgs_blue}"
else
  STACK_NAME="${STACK_NAME_GREEN:-bgs_green}"
fi
COMPOSE_FILE="${PROD_DIR}/docker-stack.${COLOR}.yml"

if [[ "${SERVICE}" != "all" ]]; then
  case "${SERVICE}" in
    auth)
      IMAGE_NAME="auth"
      SWARM_SVC="${STACK_NAME}_auth"
      export VERSION_AUTH="${TARGET_VERSION}"
      ;;
    auth-fasthttp)
      IMAGE_NAME="auth-fasthttp"
      SWARM_SVC="${STACK_NAME}_auth-fasthttp"
      export VERSION_AUTH_FAST="${TARGET_VERSION}"
      ;;
    server)
      IMAGE_NAME="server"
      SWARM_SVC="${STACK_NAME}_server"
      export VERSION_SERVER="${TARGET_VERSION}"
      ;;
    client)
      IMAGE_NAME="spa-go-fasthttp"
      SWARM_SVC="${STACK_NAME}_client"
      export VERSION_CLIENT="${TARGET_VERSION}"
      ;;
    *)
      echo "Unknown service: ${SERVICE}"
      exit 1
      ;;
  esac

  TARGET_IMAGE="${IMAGE_REGISTRY}/${IMAGE_NAME}:${TARGET_VERSION}"

  echo "=========================================================="
  echo "Deploying Single Service [${SERVICE}] to [${COLOR^^}] Pool"
  echo "Docker Context: ${DEPLOY_CONTEXT}"
  echo "Stack Name:     ${STACK_NAME}"
  echo "Swarm Service:  ${SWARM_SVC}"
  echo "Target Image:   ${TARGET_IMAGE}"
  echo "=========================================================="

  TARGET_REP=""
  case "${SERVICE}" in
    auth) TARGET_REP="${REPLICAS_AUTH:-2}" ;;
    auth-fasthttp) TARGET_REP="${REPLICAS_AUTH_FAST:-2}" ;;
    server) TARGET_REP="${REPLICAS_SERVER:-3}" ;;
    client) TARGET_REP="${REPLICAS_CLIENT:-1}" ;;
  esac

  # If replicas is 0, scale down/stop the service directly
  if [[ "${TARGET_REP}" -eq 0 ]]; then
    if docker service inspect "${SWARM_SVC}" >/dev/null 2>&1; then
      echo "==> Replicas for ${SERVICE} is 0. Scaling down/stopping ${SWARM_SVC} to 0 replicas..."
      docker service scale "${SWARM_SVC}=0"
    else
      echo "==> Service ${SWARM_SVC} does not exist and replicas is 0. Nothing to start."
    fi
  else
    if docker service inspect "${SWARM_SVC}" >/dev/null 2>&1; then
      echo "==> Updating service ${SWARM_SVC} directly with image ${TARGET_IMAGE}..."
      docker service update \
        --with-registry-auth \
        --force \
        --image "${TARGET_IMAGE}" \
        --replicas "${TARGET_REP}" \
        "${SWARM_SVC}"
    else
      echo "==> Service ${SWARM_SVC} not found in swarm. Initializing Swarm stack configuration for ${STACK_NAME}..."
      cd "${PROD_DIR}"
      docker stack deploy \
        --with-registry-auth \
        --resolve-image always \
        --compose-file "${COMPOSE_FILE}" \
        "${STACK_NAME}"

      if docker service inspect "${SWARM_SVC}" >/dev/null 2>&1; then
        echo "==> Updating ${SWARM_SVC} with image ${TARGET_IMAGE}..."
        docker service update \
          --force \
          --with-registry-auth \
          --image "${TARGET_IMAGE}" \
          --replicas "${TARGET_REP}" \
          "${SWARM_SVC}"
      fi
    fi

    echo "==> Verifying replica convergence for ${SWARM_SVC}..."
    RETRY=0
    MAX_RETRIES=20
    until docker service ls --filter "name=^${SWARM_SVC}$" --format "{{.Replicas}}" | grep -E "^[1-9][0-9]*/[1-9][0-9]*" || [ $RETRY -ge $MAX_RETRIES ]; do
      sleep 3
      RETRY=$((RETRY+1))
    done
  fi

  echo "=========================================================="
  echo "Deployment of [${SWARM_SVC}] (image: ${TARGET_IMAGE}) completed successfully!"
  echo "=========================================================="

else
  echo "=========================================================="
  echo "Deploying All Microservices in [${COLOR^^}] Stack"
  echo "Docker Context: ${DEPLOY_CONTEXT}"
  echo "Stack:        ${STACK_NAME}"
  echo "Version:      ${TARGET_VERSION}"
  echo "Registry:     ${IMAGE_REGISTRY}"
  echo "Compose File: ${COMPOSE_FILE}"
  echo "=========================================================="

  cd "${PROD_DIR}"
  docker stack deploy \
    --with-registry-auth \
    --resolve-image always \
    --compose-file "${COMPOSE_FILE}" \
    "${STACK_NAME}"

  SERVICES=("${STACK_NAME}_auth" "${STACK_NAME}_auth-fasthttp" "${STACK_NAME}_server" "${STACK_NAME}_client")

  # Force update services concurrently (Promise.all pattern)
  echo "==> Triggering concurrent rolling updates for microservices in ${STACK_NAME}..."
  for SVC in "${SERVICES[@]}"; do
    if docker service inspect "${SVC}" >/dev/null 2>&1; then
      docker service update --detach=true --force "${SVC}" >/dev/null 2>&1 &
    fi
  done
  wait

  echo "==> Concurrently verifying replica convergence for ${STACK_NAME}..."

  verify_service() {
    local SVC="$1"
    local TARGET_REP="$2"
    if [[ "${TARGET_REP}" -eq 0 ]]; then
      local RETRY=0
      local MAX_RETRIES=15
      until docker service ls --filter "name=^${SVC}$" --format "{{.Replicas}}" | grep -E "^0/0" || [ $RETRY -ge $MAX_RETRIES ]; do
        sleep 2
        RETRY=$((RETRY+1))
      done
      echo "  [OK] Service ${SVC} stopped (0/0 replicas)."
    else
      local RETRY=0
      local MAX_RETRIES=20
      until docker service ls --filter "name=^${SVC}$" --format "{{.Replicas}}" | grep -E "^[1-9][0-9]*/[1-9][0-9]*" || [ $RETRY -ge $MAX_RETRIES ]; do
        sleep 2
        RETRY=$((RETRY+1))
      done
      echo "  [OK] Service ${SVC} converged (${TARGET_REP} replicas)."
    fi
  }

  pids=()
  for SVC in "${SERVICES[@]}"; do
    TARGET_REP=""
    case "${SVC}" in
      *_auth) TARGET_REP="${REPLICAS_AUTH:-2}" ;;
      *_auth-fasthttp) TARGET_REP="${REPLICAS_AUTH_FAST:-2}" ;;
      *_server) TARGET_REP="${REPLICAS_SERVER:-3}" ;;
      *_client) TARGET_REP="${REPLICAS_CLIENT:-1}" ;;
    esac
    verify_service "${SVC}" "${TARGET_REP}" &
    pids+=($!)
  done

  # Wait for all background checks to finish (Promise.all)
  for pid in "${pids[@]}"; do
    wait "$pid"
  done

  echo "=========================================================="
  echo "Deployment of [${COLOR^^}] (v${TARGET_VERSION}) completed successfully!"
  echo "You can now test this pool via header: X-Client-Version: ${TARGET_VERSION}"
  echo "Or switch global traffic using: ./scripts/switch-traffic.sh ${COLOR}"
  echo "=========================================================="
fi
