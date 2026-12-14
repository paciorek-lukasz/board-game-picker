# Run from services/users (or `make -C services/users <target>`).
# The shared PostgreSQL and the migrations are managed from the repository root:
# `make db-up migrate-users` (see ../../Makefile and ../../docker-compose.yml).

# Local development defaults (match ../../docker-compose.yml); override with e.g. `make run USERS_GRPC_ADDR=:9000`
USERS_DB_HOST         ?= localhost
USERS_DB_PORT         ?= 5432
USERS_DB_NAME         ?= users
USERS_DB_USER         ?= users
USERS_DB_PASSWORD     ?= users
USERS_CATALOG_ADDR    ?= localhost:50051
USERS_GRPC_ADDR       ?= 127.0.0.1:50052
USERS_GRPC_REFLECTION ?= true
USERS_LOG_LEVEL       ?= info
USERS_MAX_IN_FLIGHT ?= 200

COMPOSE := docker compose -f ../../docker-compose.yml

# The namespace of the whole local system: `make k8s-up` in the repository root deploys it.
K8S_NAMESPACE := board-game-picker

.PHONY: help seed run test test-integration docker-build up logs k8s-forward k8s-logs

help:
	@echo "Available targets:"
	@sed -n 's/^##//p' $(MAKEFILE_LIST) | column -t -s ':' | sed -e 's/^/ /'

## seed:         load sample users and shelves from fixtures/users_fixture.json (idempotent; needs migrate)
seed:
	USERS_DB_HOST='$(USERS_DB_HOST)' USERS_DB_PORT='$(USERS_DB_PORT)' USERS_DB_NAME='$(USERS_DB_NAME)' \
	USERS_DB_USER='$(USERS_DB_USER)' USERS_DB_PASSWORD='$(USERS_DB_PASSWORD)' \
		go run ../../fixtures/seed users -file ../../fixtures/users_fixture.json

## run:          run the service locally (needs `make db-up migrate-users` in the repository root; AddToShelf also needs the catalog)
run:
	USERS_DB_HOST='$(USERS_DB_HOST)' USERS_DB_PORT='$(USERS_DB_PORT)' USERS_DB_NAME='$(USERS_DB_NAME)' \
	USERS_DB_USER='$(USERS_DB_USER)' USERS_DB_PASSWORD='$(USERS_DB_PASSWORD)' \
	USERS_CATALOG_ADDR='$(USERS_CATALOG_ADDR)' USERS_GRPC_ADDR='$(USERS_GRPC_ADDR)' USERS_GRPC_REFLECTION='$(USERS_GRPC_REFLECTION)' \
	USERS_LOG_LEVEL='$(USERS_LOG_LEVEL)' USERS_MAX_IN_FLIGHT='$(USERS_MAX_IN_FLIGHT)' \
		go run ./cmd/users

## docker-build: build the users image (dev tag)
docker-build:
	docker build -f Dockerfile -t game-night/users:dev ../..

## up:           start PostgreSQL and the users service as containers (run `make db-up migrate-users` in the repository root first)
up:
	$(COMPOSE) up -d --build --wait postgres users

## logs:         follow the users container logs
logs:
	$(COMPOSE) logs -f users

## k8s-forward:  forward port 50052 on localhost to the service in the local cluster (for grpcurl)
k8s-forward:
	kubectl -n $(K8S_NAMESPACE) port-forward svc/users 50052:50052

## k8s-logs:     follow the service logs in the local cluster
k8s-logs:
	kubectl -n $(K8S_NAMESPACE) logs deploy/users -f

## test:         run unit tests
test:
	go test ./...

## test-integration: run integration tests against a real PostgreSQL started with testcontainers (needs Docker)
test-integration:
	CGO_ENABLED=0 go test -tags integration ./internal/repository/postgres/...
