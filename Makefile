# Run from the repository root. Service-specific targets (run, seed, tests, Kubernetes)
# live in services/<name>/Makefile, e.g. `make -C services/catalog run`.

PROTO_DIR := proto
OUT_DIR := .

PROTO_FILES := $(shell find $(PROTO_DIR) -name "*.proto")

.PHONY: all generate clean help install-deps \
	db-up db-down db-reset createdb migrate migrate-catalog migrate-down-catalog \
	migrate-users migrate-down-users

all: generate

help:
	@echo "Available targets:"
	@sed -n 's/^##//p' $(MAKEFILE_LIST) | column -t -s ':' | sed -e 's/^/ /'

## generate:     generate Go code from the .proto files
generate:
	protoc --go_out=$(OUT_DIR) --go_opt=paths=source_relative \
	       --go-grpc_out=$(OUT_DIR) --go-grpc_opt=paths=source_relative \
	       $(PROTO_FILES)
	@echo "✅ Kod wygenerowany pomyślnie!"

## install-deps: install protoc-gen-go and protoc-gen-go-grpc
install-deps:
	go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
	go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
	@echo "✅ Wtyczki zainstalowane. Upewnij się, że $(shell go env GOPATH)/bin jest w Twoim PATH."

## clean:        delete generated .pb.go files
clean:
	find . -name "*.pb.go" -type f -delete
	@echo "🗑️ Wygenerowane pliki usunięte."

## db-up:        start the shared local PostgreSQL, wait until healthy and make sure every service database exists
db-up:
	docker compose up -d --wait postgres
	$(MAKE) createdb

## db-down:      stop local PostgreSQL (data is kept in a volume)
db-down:
	docker compose down

## db-reset:     stop PostgreSQL and DELETE its data volume (all service databases)
db-reset:
	docker compose down -v

## createdb:     create the per-service databases and roles if missing (idempotent; needs a running PostgreSQL)
createdb:
	docker compose exec -T postgres sh /docker-entrypoint-initdb.d/01-create-databases.sh

## migrate:      apply the migrations of all services
migrate: migrate-catalog migrate-users

## migrate-catalog: apply the catalog migrations
migrate-catalog:
	docker compose run --rm migrate-catalog up

## migrate-down-catalog: revert the last catalog migration
migrate-down-catalog:
	docker compose run --rm migrate-catalog down 1

## migrate-users: apply the users migrations
migrate-users:
	docker compose run --rm migrate-users up

## migrate-down-users: revert the last users migration
migrate-down-users:
	docker compose run --rm migrate-users down 1
