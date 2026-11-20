PROTO_DIR := proto
OUT_DIR := .

PROTO_FILES := $(shell find $(PROTO_DIR) -name "*.proto")

# Local development defaults (match docker-compose.yml); override with e.g. `make run-catalog CATALOG_GRPC_ADDR=:9000`
CATALOG_DB_DSN    ?= postgres://catalog:catalog@localhost:5432/catalog?sslmode=disable
CATALOG_GRPC_ADDR ?= :50051
CATALOG_LOG_LEVEL ?= info

.PHONY: all generate clean help install-deps db-up db-down db-reset migrate migrate-down run-catalog

all: generate

generate:
	protoc --go_out=$(OUT_DIR) --go_opt=paths=source_relative \
	       --go-grpc_out=$(OUT_DIR) --go-grpc_opt=paths=source_relative \
	       $(PROTO_FILES)
	@echo "✅ Kod wygenerowany pomyślnie!"

install-deps:
	go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
	go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
	@echo "✅ Wtyczki zainstalowane. Upewnij się, że $(shell go env GOPATH)/bin jest w Twoim PATH."

clean:
	find . -name "*.pb.go" -type f -delete
	@echo "🗑️ Wygenerowane pliki usunięte."

## db-up:        start local Postgres (docker compose) and wait until it is healthy
db-up:
	docker compose up -d --wait postgres

## db-down:      stop local Postgres (data is kept in a volume)
db-down:
	docker compose down

## db-reset:     stop Postgres and DELETE its data volume
db-reset:
	docker compose down -v

## migrate:      apply all catalog migrations
migrate:
	docker compose run --rm migrate up

## migrate-down: revert the last catalog migration
migrate-down:
	docker compose run --rm migrate down 1

## run-catalog:  run the catalog service locally (needs db-up and migrate)
run-catalog:
	CATALOG_DB_DSN='$(CATALOG_DB_DSN)' CATALOG_GRPC_ADDR='$(CATALOG_GRPC_ADDR)' CATALOG_LOG_LEVEL='$(CATALOG_LOG_LEVEL)' \
		go run ./services/catalog/cmd/catalog

help:
	@echo "Dostępne komendy:"
	@sed -n 's/^##//p' $(MAKEFILE_LIST) | column -t -s ':' |  sed -e 's/^/ /'
