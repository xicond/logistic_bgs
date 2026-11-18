.PHONY: help init build-v1 build-v2 infra gateway deploy-blue deploy-green switch-green switch-blue switch-split rollback status stop-blue stop-green stop-all

export DOCKER_CONTEXT ?= default

help:
	@echo "Logistic BGS - Blue/Green Docker Swarm Management"
	@echo "  make init          - Initialize Docker Swarm & overlay network"
	@echo "  make build-v1      - Build all images for v1.0.0"
	@echo "  make build-v2      - Build all images for v2.0.0"
	@echo "  make infra         - Deploy Postgres & Redis stack"
	@echo "  make gateway       - Deploy HAProxy Gateway router"
	@echo "  make deploy-blue   - Deploy Blue microservices (v1.0.0)"
	@echo "  make deploy-green  - Deploy Green microservices (v2.0.0)"
	@echo "  make switch-green  - Direct standard traffic to Green"
	@echo "  make switch-blue   - Direct standard traffic to Blue"
	@echo "  make switch-split  - Enable 50/50 Canary split"
	@echo "  make rollback      - Emergency rollback to previous color"
	@echo "  make status        - View Swarm services and active pool"
	@echo "  make stop-blue     - Tear down Blue stack"
	@echo "  make stop-green    - Tear down Green stack"
	@echo "  make stop-all      - Tear down all stacks"

init:
	@./scripts/init-swarm.sh

build-v1:
	@./scripts/build-images.sh 1.0.0

build-v2:
	@./scripts/build-images.sh 2.0.0

infra:
	@./scripts/deploy-infra.sh

gateway:
	@./scripts/deploy-gateway.sh

deploy-blue:
	@./scripts/deploy-color.sh blue 1.0.0

deploy-green:
	@./scripts/deploy-color.sh green 2.0.0

switch-green:
	@./scripts/switch-traffic.sh green

switch-blue:
	@./scripts/switch-traffic.sh blue

switch-split:
	@./scripts/switch-traffic.sh split

rollback:
	@./scripts/rollback.sh

status:
	@./scripts/status.sh

stop-blue:
	@docker stack rm bgs_blue

stop-green:
	@docker stack rm bgs_green

stop-all:
	@docker stack rm bgs_blue bgs_green bgs_gateway bgs_infra
