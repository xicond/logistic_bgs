#!/usr/bin/env bash
set -euo pipefail

PROD_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SCRIPTS_DIR="${PROD_DIR}/scripts"

usage() {
  cat <<EOF
Logistic BGS - Blue/Green Docker Swarm Deployment Manager

Usage:
  ./deploy.sh <command> [arguments...]

Commands:
  init                                 Initialize Docker Swarm node & overlay network (bgs-net)
  build <version> [service] [repo]     Build Docker image(s) (services: auth, auth-fasthttp, server, client, worker, gateway, all)
  push <version> [service] [repo]      Push Docker image(s) to registry (services: auth, auth-fasthttp, server, client, worker, gateway, all)
  infra [service|port] [registry|ver] [--update-config]  Deploy shared persistent infrastructure (Postgres, Redis, Loki, Worker)
  gateway [--update-config]                             Deploy HAProxy Gateway reverse proxy (or config-only update)
  blue [version] [service] [repo]      Deploy Blue stack or specific microservice
  green [version] [service] [repo]     Deploy Green stack or specific microservice
  switch <color|split>                 Switch active traffic (green, blue, or split for 50/50 canary)
  rollback                             Instantly switch active traffic to previous color
  status                               Show Swarm service states, replicas, and active pool
  stop <blue|green|gateway|infra|all>  Remove specific stack from Swarm cluster

Examples:
  # Deploy full Blue stack:
  ./deploy.sh init
  ./deploy.sh infra
  ./deploy.sh build 1.0.0
  ./deploy.sh push 1.0.0 registry.brinks.co.id/bgs-billing
  ./deploy.sh blue 1.0.0 registry.brinks.co.id/bgs-billing
  ./deploy.sh gateway
  ./deploy.sh switch blue

  # Deploy single service update (e.g. server only):
  ./deploy.sh build 1.0.1 server registry.brinks.co.id/bgs-billing
  ./deploy.sh push 1.0.1 server registry.brinks.co.id/bgs-billing
  ./deploy.sh blue 1.0.1 server registry.brinks.co.id/bgs-billing

  # Zero-downtime Green release (full or per-service):
  ./deploy.sh build 2.0.0 all registry.brinks.co.id/bgs-billing
  ./deploy.sh push 2.0.0 all registry.brinks.co.id/bgs-billing
  ./deploy.sh green 2.0.0 registry.brinks.co.id/bgs-billing
  # Test Green: curl -H "X-Client-Version: 2.0.0" http://localhost/api/ping
  ./deploy.sh switch green
EOF
  exit 1
}

CMD="${1:-}"
shift || true

case "${CMD}" in
  init)
    "${SCRIPTS_DIR}/init-swarm.sh"
    ;;
  build)
    export DOCKER_CONTEXT="${DOCKER_BUILD_CONTEXT:-default}"
    "${SCRIPTS_DIR}/build-images.sh" "$@"
    ;;
  push)
    export DOCKER_CONTEXT="${DOCKER_PUSH_CONTEXT:-${DOCKER_BUILD_CONTEXT:-default}}"
    "${SCRIPTS_DIR}/push-images.sh" "$@"
    ;;
  infra)
    "${SCRIPTS_DIR}/deploy-infra.sh" "$@"
    ;;
  gateway)
    "${SCRIPTS_DIR}/deploy-gateway.sh" "$@"
    ;;
  blue)
    "${SCRIPTS_DIR}/deploy-color.sh" blue "$@"
    ;;
  green)
    "${SCRIPTS_DIR}/deploy-color.sh" green "$@"
    ;;
  switch)
    "${SCRIPTS_DIR}/switch-traffic.sh" "$@"
    ;;
  rollback)
    "${SCRIPTS_DIR}/rollback.sh"
    ;;
  status)
    "${SCRIPTS_DIR}/status.sh"
    ;;
  stop)
    TARGET="${1:-}"
    CLI_STACK_NAME_BLUE="${STACK_NAME_BLUE:-}"
    CLI_STACK_NAME_GREEN="${STACK_NAME_GREEN:-}"
    CLI_STACK_NAME_GATEWAY="${STACK_NAME_GATEWAY:-}"
    CLI_STACK_NAME_INFRA="${STACK_NAME_INFRA:-}"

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
    [[ -n "${CLI_STACK_NAME_BLUE}" ]] && STACK_NAME_BLUE="${CLI_STACK_NAME_BLUE}"
    [[ -n "${CLI_STACK_NAME_GREEN}" ]] && STACK_NAME_GREEN="${CLI_STACK_NAME_GREEN}"
    [[ -n "${CLI_STACK_NAME_GATEWAY}" ]] && STACK_NAME_GATEWAY="${CLI_STACK_NAME_GATEWAY}"
    [[ -n "${CLI_STACK_NAME_INFRA}" ]] && STACK_NAME_INFRA="${CLI_STACK_NAME_INFRA}"
    STACK_BLUE="${STACK_NAME_BLUE:-bgs_blue}"
    STACK_GREEN="${STACK_NAME_GREEN:-bgs_green}"
    STACK_GATEWAY="${STACK_NAME_GATEWAY:-bgs_gateway}"
    STACK_INFRA="${STACK_NAME_INFRA:-bgs_infra}"

    case "${TARGET}" in
      blue)
        echo "==> Removing Blue stack (${STACK_BLUE})..."
        docker stack rm "${STACK_BLUE}"
        echo "==> Waiting for stack ${STACK_BLUE} to completely terminate..."
        while docker stack services "${STACK_BLUE}" >/dev/null 2>&1; do
          sleep 1
        done
        ;;
      green)
        echo "==> Removing Green stack (${STACK_GREEN})..."
        docker stack rm "${STACK_GREEN}"
        echo "==> Waiting for stack ${STACK_GREEN} to completely terminate..."
        while docker stack services "${STACK_GREEN}" >/dev/null 2>&1; do
          sleep 1
        done
        ;;
      gateway)
        echo "==> Removing Gateway stack (${STACK_GATEWAY})..."
        docker stack rm "${STACK_GATEWAY}"
        ;;
      infra)
        echo "==> Removing Infrastructure stack (${STACK_INFRA})..."
        docker stack rm "${STACK_INFRA}"
        ;;
      all)
        echo "==> Removing all Logistic BGS stacks..."
        docker stack rm "${STACK_BLUE}" "${STACK_GREEN}" "${STACK_GATEWAY}" "${STACK_INFRA}" || true
        ;;
      *)
        echo "Usage: ./deploy.sh stop <blue|green|gateway|infra|all>"
        exit 1
        ;;
    esac
    ;;
  *)
    usage
    ;;
esac
