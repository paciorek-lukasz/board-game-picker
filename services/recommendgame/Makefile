# Run from services/recommendgame (or `make -C services/recommendgame <target>`).
# The services it reads from, and the PostgreSQL behind them, are managed from the repository
# root: `make start` (see ../../Makefile and ../../docker-compose.yml). recommendgame itself has
# no database.

# Local development defaults (match ../../docker-compose.yml); override with e.g. `make run RECOMMEND_GRPC_ADDR=:9000`
RECOMMEND_CATALOG_ADDR          ?= localhost:50051
RECOMMEND_USERS_ADDR            ?= localhost:50052
RECOMMEND_GRPC_ADDR             ?= 127.0.0.1:50053
RECOMMEND_GRPC_REFLECTION       ?= true
RECOMMEND_LOG_LEVEL             ?= info
RECOMMEND_INDEX_TTL             ?= 5m
RECOMMEND_MAX_CONCURRENT_RANKING ?= 8
RECOMMEND_MAX_IN_FLIGHT         ?= 100

COMPOSE := docker compose -f ../../docker-compose.yml

# The namespace of the whole local system: `make k8s-up` in the repository root deploys it.
K8S_NAMESPACE := board-game-picker

.PHONY: help run test test-integration docker-build up logs k8s-forward k8s-logs

help:
	@echo "Available targets:"
	@sed -n 's/^##//p' $(MAKEFILE_LIST) | column -t -s ':' | sed -e 's/^/ /'

## run:          run the service locally (needs `make start` in the repository root for the catalog and users)
run:
	RECOMMEND_CATALOG_ADDR='$(RECOMMEND_CATALOG_ADDR)' RECOMMEND_USERS_ADDR='$(RECOMMEND_USERS_ADDR)' \
	RECOMMEND_GRPC_ADDR='$(RECOMMEND_GRPC_ADDR)' RECOMMEND_GRPC_REFLECTION='$(RECOMMEND_GRPC_REFLECTION)' \
	RECOMMEND_LOG_LEVEL='$(RECOMMEND_LOG_LEVEL)' RECOMMEND_INDEX_TTL='$(RECOMMEND_INDEX_TTL)' \
	RECOMMEND_MAX_CONCURRENT_RANKING='$(RECOMMEND_MAX_CONCURRENT_RANKING)' RECOMMEND_MAX_IN_FLIGHT='$(RECOMMEND_MAX_IN_FLIGHT)' \
		go run ./cmd/recommendgame

## docker-build: build the recommendgame image (dev tag)
docker-build:
	docker build -f Dockerfile -t game-night/recommendgame:dev ../..

## up:           start the recommendgame container (run `make start` in the repository root first for the catalog and users)
up:
	$(COMPOSE) up -d --build --wait recommendgame

## logs:         follow the recommendgame container logs
logs:
	$(COMPOSE) logs -f recommendgame

## k8s-forward:  forward port 50053 on localhost to the service in the local cluster (for grpcurl)
k8s-forward:
	kubectl -n $(K8S_NAMESPACE) port-forward svc/recommendgame 50053:50053

## k8s-logs:     follow the service logs in the local cluster
k8s-logs:
	kubectl -n $(K8S_NAMESPACE) logs deploy/recommendgame -f

## test:         run unit tests (with the race detector)
test:
	go test -race ./...

## test-integration: run the integration tests against the real catalog and users (needs `make start` in the repository root)
test-integration:
	CGO_ENABLED=0 go test -tags integration -count=1 ./internal/service/...
