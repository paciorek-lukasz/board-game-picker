# Run from services/gateway (or `make -C services/gateway <target>`).
# The services behind the gateway and their database are managed from the repository root:
# `make start` runs everything, including the gateway as a container.

# Local development defaults (match ../../docker-compose.yml); override with e.g. `make run GATEWAY_HTTP_ADDR=:9000`.
# The cookie of the refresh token is not Secure here: locally the gateway is reached over plain HTTP.
GATEWAY_HTTP_ADDR          ?= 127.0.0.1:8080
GATEWAY_CATALOG_ADDR       ?= localhost:50051
GATEWAY_USERS_ADDR         ?= localhost:50052
GATEWAY_RECOMMENDGAME_ADDR ?= localhost:50053
GATEWAY_AUTH_ADDR          ?= localhost:50054
GATEWAY_COOKIE_SECURE      ?= false
GATEWAY_LOG_LEVEL          ?= info

export GATEWAY_HTTP_ADDR GATEWAY_CATALOG_ADDR GATEWAY_USERS_ADDR GATEWAY_RECOMMENDGAME_ADDR
export GATEWAY_AUTH_ADDR GATEWAY_COOKIE_SECURE GATEWAY_LOG_LEVEL

COMPOSE := docker compose -f ../../docker-compose.yml

# The namespace of the whole local system: `make k8s-up` in the repository root deploys it.
K8S_NAMESPACE := board-game-picker

.PHONY: help secrets run test docker-build up logs k8s-forward k8s-logs

help:
	@echo "Available targets:"
	@sed -n 's/^##//p' $(MAKEFILE_LIST) | column -t -s ':' | sed -e 's/^/ /'

## secrets:      create the local keys in ../../.local, among them the public key of the tokens (kept if they exist)
secrets:
	../../deploy/local-auth-secrets.sh

## run:          run the gateway locally (needs the services from `make start`; stop the gateway container first)
run: secrets
	GATEWAY_JWT_PUBLIC_KEY="$$(cat ../../.local/jwt-public.pem)" go run ./cmd/gateway

## docker-build: build the gateway image (dev tag)
docker-build:
	docker build -f Dockerfile -t game-night/gateway:dev ../..

## up:           start the gateway and the services it needs as containers (run `make db-up migrate` in the repository root first)
up: secrets
	$(COMPOSE) up -d --build --wait catalog users recommendgame auth gateway

## logs:         follow the gateway container logs
logs:
	$(COMPOSE) logs -f gateway

## k8s-forward:  forward port 8080 on localhost to the gateway in the local cluster
k8s-forward:
	kubectl -n $(K8S_NAMESPACE) port-forward svc/gateway 8080:8080

## k8s-logs:     follow the gateway logs in the local cluster
k8s-logs:
	kubectl -n $(K8S_NAMESPACE) logs deploy/gateway -f

## test:         run unit tests
test:
	go test ./...
