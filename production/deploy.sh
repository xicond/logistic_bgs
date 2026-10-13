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
  init                  Initialize Docker Swarm node & overlay network (bgs-net)
  build <version>       Build and tag microservices & gateway Docker images
  push <version>        Push built images to remote container registry
  infra                 Deploy shared persistent infrastructure (Postgres + Redis)
  gateway               Deploy HAProxy Gateway reverse proxy
  blue [version]        Deploy Blue microservices stack (auth, auth-fasthttp, server, client)
  green [version]       Deploy Green microservices stack (auth, auth-fasthttp, server, client)
  switch <color|split>  Switch active traffic (green, blue, or split for 50/50 canary)
  rollback              Instantly switch active traffic to previous color
  status                Show Swarm service states, replicas, and active pool
  stop <blue|green|all> Remove specific stack from Swarm cluster

Examples:
  ./deploy.sh init
  ./deploy.sh build 1.0.0
  ./deploy.sh push 1.0.0
  ./deploy.sh infra
  ./deploy.sh blue 1.0.0
  ./deploy.sh gateway
  ./deploy.sh switch blue

  # Later, for zero-downtime Green release:
  ./deploy.sh build 2.0.0
  ./deploy.sh push 2.0.0
  ./deploy.sh green 2.0.0
  # (Test Green with: curl -H "X-Client-Version: 2.0.0" http://localhost/api/ping)
  ./deploy.sh switch green
  # (Or canary 50/50: ./deploy.sh switch split)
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
    "${SCRIPTS_DIR}/build-images.sh" "$@"
    ;;
  push)
    "${SCRIPTS_DIR}/push-images.sh" "$@"
    ;;
  infra)
    "${SCRIPTS_DIR}/deploy-infra.sh"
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
    case "${TARGET}" in
      blue)
        echo "==> Removing Blue stack (bgs_blue)..."
        docker stack rm bgs_blue
        ;;
      green)
        echo "==> Removing Green stack (bgs_green)..."
        docker stack rm bgs_green
        ;;
      all)
        echo "==> Removing all Logistic BGS stacks..."
        docker stack rm bgs_blue bgs_green bgs_gateway bgs_infra || true
        ;;
      *)
        echo "Usage: ./deploy.sh stop <blue|green|all>"
        exit 1
        ;;
    esac
    ;;
  *)
    usage
    ;;
esac
