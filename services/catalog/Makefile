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

.PHONY: help db-up db-down db-reset migrate migrate-down seed run \
	test test-integration docker-build up logs \
	k8s-build k8s-up k8s-seed k8s-forward k8s-logs k8s-down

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

## k8s-build:    build the catalog and catalog-migrate images for the local cluster
k8s-build:
	docker build -f Dockerfile -t catalog:dev ../..
	docker build -f Dockerfile --target migrate -t catalog-migrate:dev ../..

## k8s-up:       build images, deploy PostgreSQL, migrations and the service to the local cluster
k8s-up: k8s-build
	kubectl -n catalog delete job catalog-migrate --ignore-not-found # Jobs are immutable: rerun the migrations
	kubectl apply -k deploy/k8s/overlays/local
	kubectl -n catalog rollout status statefulset/postgres --timeout=180s
	kubectl -n catalog wait --for=condition=complete job/catalog-migrate --timeout=180s
	kubectl -n catalog rollout status deployment/catalog --timeout=120s

## k8s-seed:     load the sample games into the cluster's PostgreSQL (via a temporary port-forward)
k8s-seed:
	kubectl -n catalog port-forward svc/postgres 55432:5432 >/dev/null & PF=$$!; \
	for i in $$(seq 1 30); do nc -z localhost 55432 && break; sleep 1; done; \
	CATALOG_DB_HOST=localhost CATALOG_DB_PORT=55432 CATALOG_DB_NAME='$(CATALOG_DB_NAME)' \
	CATALOG_DB_USER='$(CATALOG_DB_USER)' CATALOG_DB_PASSWORD='$(CATALOG_DB_PASSWORD)' \
		go run ../../fixtures/seed -file ../../fixtures/games_fixture.json; RC=$$?; kill $$PF; exit $$RC

## k8s-forward:  forward localhost:50051 to the service in the cluster (for grpcurl)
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
