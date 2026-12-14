# Run from services/catalog (or `make -C services/catalog <target>`).
# The shared PostgreSQL and the migrations are managed from the repository root:
# `make db-up migrate-catalog` (see ../../Makefile and ../../docker-compose.yml).

# Local development defaults (match ../../docker-compose.yml); override with e.g. `make run CATALOG_GRPC_ADDR=:9000`
CATALOG_DB_HOST         ?= localhost
CATALOG_DB_PORT         ?= 5432
CATALOG_DB_NAME         ?= catalog
CATALOG_DB_USER         ?= catalog
CATALOG_DB_PASSWORD     ?= catalog
CATALOG_GRPC_ADDR       ?= 127.0.0.1:50051
CATALOG_GRPC_REFLECTION ?= true
CATALOG_LOG_LEVEL       ?= info
CATALOG_MAX_IN_FLIGHT ?= 200

COMPOSE := docker compose -f ../../docker-compose.yml

.PHONY: help seed run \
	test test-integration docker-build up logs \
	k8s-build k8s-up k8s-seed k8s-forward k8s-logs k8s-down

help:
	@echo "Available targets:"
	@sed -n 's/^##//p' $(MAKEFILE_LIST) | column -t -s ':' | sed -e 's/^/ /'

## seed:         load sample games from fixtures/games_fixture.json (idempotent; needs migrate)
seed:
	CATALOG_DB_HOST='$(CATALOG_DB_HOST)' CATALOG_DB_PORT='$(CATALOG_DB_PORT)' CATALOG_DB_NAME='$(CATALOG_DB_NAME)' \
	CATALOG_DB_USER='$(CATALOG_DB_USER)' CATALOG_DB_PASSWORD='$(CATALOG_DB_PASSWORD)' \
		go run ../../fixtures/seed games -file ../../fixtures/games_fixture.json

## run:          run the service locally (needs `make db-up migrate-catalog` in the repository root)
run:
	CATALOG_DB_HOST='$(CATALOG_DB_HOST)' CATALOG_DB_PORT='$(CATALOG_DB_PORT)' CATALOG_DB_NAME='$(CATALOG_DB_NAME)' \
	CATALOG_DB_USER='$(CATALOG_DB_USER)' CATALOG_DB_PASSWORD='$(CATALOG_DB_PASSWORD)' \
	CATALOG_GRPC_ADDR='$(CATALOG_GRPC_ADDR)' CATALOG_GRPC_REFLECTION='$(CATALOG_GRPC_REFLECTION)' \
	CATALOG_LOG_LEVEL='$(CATALOG_LOG_LEVEL)' CATALOG_MAX_IN_FLIGHT='$(CATALOG_MAX_IN_FLIGHT)' \
		go run ./cmd/catalog

## docker-build: build the catalog image (dev tag)
docker-build:
	docker build -f Dockerfile -t catalog:dev ../..

## up:           start PostgreSQL and the catalog service as containers (run `make db-up migrate-catalog` in the repository root first)
up:
	$(COMPOSE) up -d --build --wait postgres catalog

## logs:         follow the catalog container logs
logs:
	$(COMPOSE) logs -f catalog

## k8s-build:    build the catalog and catalog-migrate images for the local cluster
k8s-build:
	docker build --provenance=false -f Dockerfile -t catalog:dev ../..
	docker build --provenance=false -f Dockerfile --target migrate -t catalog-migrate:dev ../..

## k8s-up:       build images, deploy PostgreSQL, migrations and the service to the local cluster
k8s-up: k8s-build
	kubectl -n catalog delete job catalog-migrate --ignore-not-found # Jobs are immutable: rerun the migrations
	../../deploy/k8s/apply-with-content-tags.sh deploy/k8s/overlays/local catalog:dev catalog-migrate:dev
	kubectl -n catalog rollout status statefulset/postgres --timeout=180s
	kubectl -n catalog wait --for=condition=complete job/catalog-migrate --timeout=180s
	kubectl -n catalog rollout status deployment/catalog --timeout=120s

## k8s-seed:     load the sample games into the cluster's PostgreSQL (via a temporary port-forward)
k8s-seed:
	kubectl -n catalog port-forward svc/postgres 55432:5432 >/dev/null & PF=$$!; \
	for i in $$(seq 1 30); do nc -z localhost 55432 && break; sleep 1; done; \
	CATALOG_DB_HOST=localhost CATALOG_DB_PORT=55432 CATALOG_DB_NAME='$(CATALOG_DB_NAME)' \
	CATALOG_DB_USER='$(CATALOG_DB_USER)' CATALOG_DB_PASSWORD='$(CATALOG_DB_PASSWORD)' \
		go run ../../fixtures/seed games -file ../../fixtures/games_fixture.json; RC=$$?; kill $$PF; exit $$RC

## k8s-forward:  forward port 50051 on localhost to the service in the cluster (for grpcurl)
k8s-forward:
	kubectl -n catalog port-forward svc/catalog 50051:50051

## k8s-logs:     follow the service logs in the cluster
k8s-logs:
	kubectl -n catalog logs deploy/catalog -f

## k8s-down:     delete the namespace (and the database data) from the local cluster
k8s-down:
	kubectl delete namespace catalog --ignore-not-found

## test:         run unit tests
test:
	go test ./...

## test-integration: run integration tests against a real PostgreSQL started with testcontainers (needs Docker)
test-integration:
	CGO_ENABLED=0 go test -tags integration ./internal/repository/postgres/...
