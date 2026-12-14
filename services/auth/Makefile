# Run from services/auth (or `make -C services/auth <target>`).
# The shared PostgreSQL and the migrations are managed from the repository root:
# `make db-up migrate-auth` (see ../../Makefile and ../../docker-compose.yml).

# Local development defaults (match ../../docker-compose.yml); override with e.g. `make run AUTH_GRPC_ADDR=:9000`
AUTH_DB_HOST         ?= localhost
AUTH_DB_PORT         ?= 5432
AUTH_DB_NAME         ?= auth
AUTH_DB_USER         ?= auth
AUTH_DB_PASSWORD     ?= auth
AUTH_USERS_ADDR      ?= localhost:50052
AUTH_GRPC_ADDR       ?= 127.0.0.1:50054
AUTH_GRPC_REFLECTION ?= true
AUTH_LOG_LEVEL       ?= info

export AUTH_DB_HOST AUTH_DB_PORT AUTH_DB_NAME AUTH_DB_USER AUTH_DB_PASSWORD
export AUTH_USERS_ADDR AUTH_GRPC_ADDR AUTH_GRPC_REFLECTION AUTH_LOG_LEVEL

COMPOSE := docker compose -f ../../docker-compose.yml

# The namespace of the whole local system: `make k8s-up` in the repository root deploys it.
K8S_NAMESPACE := board-game-picker

.PHONY: help secrets seed run test test-integration docker-build up logs k8s-forward k8s-logs

help:
	@echo "Available targets:"
	@sed -n 's/^##//p' $(MAKEFILE_LIST) | column -t -s ':' | sed -e 's/^/ /'

## secrets:      create the local signing key and passwords in ../../.local (kept if they exist)
secrets:
	../../deploy/local-auth-secrets.sh

## seed:         passwords for the sample users and the first admin (needs migrate, seeded users and a running users service)
seed: secrets
	set -a; . ../../.local/seed.env; set +a; go run ./cmd/auth seed -file ../../fixtures/users_fixture.json

## run:          run the service locally (needs `make db-up migrate-auth` in the repository root; also needs users)
run: secrets
	AUTH_JWT_PRIVATE_KEY="$$(cat ../../.local/jwt.pem)" go run ./cmd/auth

## docker-build: build the auth image (dev tag)
docker-build:
	docker build -f Dockerfile -t game-night/auth:dev ../..

## up:           start PostgreSQL, users and auth as containers (run `make db-up migrate` in the repository root first)
up: secrets
	$(COMPOSE) up -d --build --wait postgres users auth

## logs:         follow the auth container logs
logs:
	$(COMPOSE) logs -f auth

## k8s-forward:  forward port 50054 on localhost to the service in the local cluster (for grpcurl)
k8s-forward:
	kubectl -n $(K8S_NAMESPACE) port-forward svc/auth 50054:50054

## k8s-logs:     follow the service logs in the local cluster
k8s-logs:
	kubectl -n $(K8S_NAMESPACE) logs deploy/auth -f

## test:         run unit tests
test:
	go test ./...

## test-integration: run integration tests against a real PostgreSQL started with testcontainers (needs Docker)
test-integration:
	CGO_ENABLED=0 go test -tags integration ./internal/repository/postgres/...
