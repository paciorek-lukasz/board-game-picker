# Run from services/catalog (or `make -C services/catalog <target>`).

# Local development defaults (match docker-compose.yml); override with e.g. `make run CATALOG_GRPC_ADDR=:9000`
CATALOG_DB_HOST         ?= localhost
CATALOG_DB_PORT         ?= 5432
CATALOG_DB_NAME         ?= catalog
CATALOG_DB_USER         ?= catalog
CATALOG_DB_PASSWORD     ?= catalog
CATALOG_GRPC_ADDR       ?= :50051
CATALOG_GRPC_REFLECTION ?= true
CATALOG_LOG_LEVEL       ?= info

.PHONY: help db-up db-down db-reset migrate migrate-down seed run test docker-build up logs test-integration

help:
	@echo "Available targets:"
	@sed -n 's/^##//p' $(MAKEFILE_LIST) | column -t -s ':' | sed -e 's/^/ /'

## db-up:        start local Postgres (docker compose) and wait until it is healthy
db-up:
	docker compose up -d --wait postgres

## db-down:      stop local Postgres (data is kept in a volume)
db-down:
	docker compose down

## db-reset:     stop Postgres and DELETE its data volume
db-reset:
	docker compose down -v

## migrate:      apply all migrations
migrate:
	docker compose run --rm migrate up

## migrate-down: revert the last migration
migrate-down:
	docker compose run --rm migrate down 1

## seed:         load sample games from fixtures/games_fixture.json (idempotent; needs migrate)
seed:
	CATALOG_DB_HOST='$(CATALOG_DB_HOST)' CATALOG_DB_PORT='$(CATALOG_DB_PORT)' CATALOG_DB_NAME='$(CATALOG_DB_NAME)' \
	CATALOG_DB_USER='$(CATALOG_DB_USER)' CATALOG_DB_PASSWORD='$(CATALOG_DB_PASSWORD)' \
		go run ../../fixtures/seed -file ../../fixtures/games_fixture.json

## run:          run the service locally (needs db-up and migrate)
run:
	CATALOG_DB_HOST='$(CATALOG_DB_HOST)' CATALOG_DB_PORT='$(CATALOG_DB_PORT)' CATALOG_DB_NAME='$(CATALOG_DB_NAME)' \
	CATALOG_DB_USER='$(CATALOG_DB_USER)' CATALOG_DB_PASSWORD='$(CATALOG_DB_PASSWORD)' \
	CATALOG_GRPC_ADDR='$(CATALOG_GRPC_ADDR)' CATALOG_GRPC_REFLECTION='$(CATALOG_GRPC_REFLECTION)' \
	CATALOG_LOG_LEVEL='$(CATALOG_LOG_LEVEL)' \
		go run ./cmd/catalog

## docker-build: build the catalog image (tag: catalog:dev)
docker-build:
	docker build -f Dockerfile -t catalog:dev ../..

## up:           start PostgreSQL and the catalog service as containers (run migrate first)
up:
	docker compose up -d --build --wait postgres catalog

## logs:         follow the catalog container logs
logs:
	docker compose logs -f catalog

## test:         run unit tests
test:
	go test ./...

## test-integration: run integration tests against a real PostgreSQL started with testcontainers (needs Docker)
test-integration:
	CGO_ENABLED=0 go test -tags integration ./internal/repository/postgres/...
