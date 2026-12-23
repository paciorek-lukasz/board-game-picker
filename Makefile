# Run from the repository root. Service-specific targets (run, seed, tests, Kubernetes)
# live in services/<name>/Makefile, e.g. `make -C services/catalog run`.

PROTO_DIR := proto
OUT_DIR := .

PROTO_FILES := $(shell find $(PROTO_DIR) -name "*.proto")

.PHONY: all generate clean help install-deps \
	start stop status seed loadtest loadtest-recommendgame loadtest-gateway \
	db-up db-down db-reset createdb migrate migrate-catalog migrate-down-catalog \
	migrate-users migrate-down-users migrate-auth migrate-down-auth auth-secrets seed-auth loadtest-auth \
	k8s-build k8s-up k8s-seed k8s-down k8s-publish k8s-vps-apply \
	web-install web-dev web-test web-lint web-build web-e2e

all: generate

help:
	@echo "Available targets:"
	@sed -n 's/^##//p' $(MAKEFILE_LIST) | column -t -s ':' | sed -e 's/^/ /'

## start:        everything with one command - PostgreSQL, migrations, sample data, catalog, users, recommendgame, auth, gateway and web containers, demo accounts
start: db-up migrate seed auth-secrets
	docker compose up -d --build --wait catalog users recommendgame auth gateway web
	$(MAKE) seed-auth
	@echo "✅ Gotowe: strona na http://localhost:8081 (nginx: pliki i /v1 do gatewaya); gateway (HTTP) na http://localhost:8080; za nim catalog na localhost:50051, users na localhost:50052, recommendgame na localhost:50053, auth na localhost:50054 (dane zostają w wolumenie; 'make stop' zatrzymuje całość)."
	@echo "   Sprawdź: curl http://localhost:8080/v1/game-attributes   albo   grpcurl -plaintext localhost:50052 list"
	@echo "   Hasła kont demo i admina: .local/seed.env"

## stop:         stop everything started by `make start` (the data is kept; `make db-reset` deletes it)
stop:
	docker compose down

## status:       show the state of the containers
status:
	docker compose ps

## seed:         load the sample games and users into the local PostgreSQL (idempotent; needs `make db-up migrate`)
seed:
	$(MAKE) -C services/catalog seed
	$(MAKE) -C services/users seed

## loadtest:     ghz load test of catalog and users at the same time (needs `make start`; DURATION=10s to shorten)
loadtest:
	./loadtest/run.sh

## auth-secrets: create the local signing key of auth, its public half for the gateway and the demo passwords in .local/ (the keys are derived again)
auth-secrets:
	./deploy/local-auth-secrets.sh

## seed-auth:    give the sample users their passwords and create the admin (needs `make seed` and a running users)
seed-auth: auth-secrets
	$(MAKE) -C services/auth seed

## loadtest-auth: memory and throughput of auth.Login in its container (needs `make start`; DURATION=10s, LEVELS="1 20 100")
loadtest-auth:
	./loadtest/auth.sh

## loadtest-recommendgame: load test of the heaviest recommendgame call with memory/CPU peaks (needs `make start`; DURATION=10s, LEVELS="1 5 20")
loadtest-recommendgame:
	./loadtest/recommendgame.sh

## loadtest-gateway: HTTP load test of the gateway with memory peaks of it and the services (needs `make start`; DURATION=10, LEVELS="1 20 100", SCENARIOS="browse shelf")
loadtest-gateway:
	./loadtest/gateway.sh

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
migrate: migrate-catalog migrate-users migrate-auth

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

## migrate-auth: apply the auth migrations
migrate-auth:
	docker compose run --rm migrate-auth up

## migrate-down-auth: revert the last auth migration
migrate-down-auth:
	docker compose run --rm migrate-auth down 1

# --- The whole system on a local Kubernetes cluster (Docker Desktop: Settings > Kubernetes) ---
# One PostgreSQL with a database per service, catalog, users, recommendgame, auth and gateway, in the namespace below.
# (Each service can also run alone: `make -C services/catalog k8s-up`.)
K8S_NAMESPACE := board-game-picker
# the passwords of the database roles: the throw-away local ones; against a real cluster pass the ones in its Secrets
CATALOG_DB_PASSWORD ?= catalog
USERS_DB_PASSWORD ?= users
AUTH_DB_PASSWORD ?= auth

## k8s-build:    build the images of all services (and their migration images) for the local cluster
k8s-build:
	docker build --provenance=false -f services/catalog/Dockerfile -t catalog:dev .
	docker build --provenance=false -f services/catalog/Dockerfile --target migrate -t catalog-migrate:dev .
	docker build --provenance=false -f services/users/Dockerfile -t game-night/users:dev .
	docker build --provenance=false -f services/users/Dockerfile --target migrate -t game-night/users-migrate:dev .
	docker build --provenance=false -f services/recommendgame/Dockerfile -t game-night/recommendgame:dev .
	docker build --provenance=false -f services/auth/Dockerfile -t game-night/auth:dev .
	docker build --provenance=false -f services/auth/Dockerfile --target migrate -t game-night/auth-migrate:dev .
	docker build --provenance=false -f services/gateway/Dockerfile -t game-night/gateway:dev .
	docker build --provenance=false -t game-night/web:dev web

## k8s-up:       build images, deploy PostgreSQL, the migrations and all services to the local cluster
k8s-up: k8s-build auth-secrets
	kubectl apply -f deploy/k8s/local/namespace.yaml
	kubectl -n $(K8S_NAMESPACE) create secret generic auth-keys --from-file=private-key=.local/jwt.pem \
		--dry-run=client -o yaml | kubectl apply -f -
	kubectl -n $(K8S_NAMESPACE) create configmap gateway-jwt --from-file=public-key=.local/jwt-public.pem \
		--dry-run=client -o yaml | kubectl apply -f -
	kubectl -n $(K8S_NAMESPACE) delete job catalog-migrate users-migrate auth-migrate --ignore-not-found # Jobs are immutable: rerun the migrations
	./deploy/k8s/apply-with-content-tags.sh deploy/k8s/local \
		catalog:dev catalog-migrate:dev game-night/users:dev game-night/users-migrate:dev game-night/recommendgame:dev \
		game-night/auth:dev game-night/auth-migrate:dev game-night/gateway:dev game-night/web:dev
	kubectl -n $(K8S_NAMESPACE) rollout status statefulset/postgres --timeout=180s
	kubectl -n $(K8S_NAMESPACE) wait --for=condition=complete job/catalog-migrate job/users-migrate job/auth-migrate --timeout=180s
	kubectl -n $(K8S_NAMESPACE) rollout status deployment/catalog deployment/users deployment/recommendgame deployment/auth deployment/gateway deployment/web --timeout=120s

## k8s-seed:     load the sample games and users into the cluster's PostgreSQL (via a temporary port-forward), with the demo accounts
k8s-seed: auth-secrets
	kubectl -n $(K8S_NAMESPACE) port-forward svc/postgres 55432:5432 >/dev/null & PF=$$!; \
	for i in $$(seq 1 30); do nc -z localhost 55432 && break; sleep 1; done; \
	(cd fixtures/seed && \
	CATALOG_DB_HOST=localhost CATALOG_DB_PORT=55432 CATALOG_DB_NAME=catalog CATALOG_DB_USER=catalog CATALOG_DB_PASSWORD='$(CATALOG_DB_PASSWORD)' \
		go run . games -file ../games_fixture.json && \
	USERS_DB_HOST=localhost USERS_DB_PORT=55432 USERS_DB_NAME=users USERS_DB_USER=users USERS_DB_PASSWORD='$(USERS_DB_PASSWORD)' \
		go run . users -file ../users_fixture.json); RC=$$?; kill $$PF; exit $$RC
	kubectl -n $(K8S_NAMESPACE) port-forward svc/postgres 55432:5432 >/dev/null & PF=$$!; \
	kubectl -n $(K8S_NAMESPACE) port-forward svc/users 55052:50052 >/dev/null & PF_USERS=$$!; \
	for port in 55432 55052; do for i in $$(seq 1 30); do nc -z localhost $$port && break; sleep 1; done; done; \
	$(MAKE) -C services/auth seed AUTH_DB_PORT=55432 AUTH_DB_PASSWORD='$(AUTH_DB_PASSWORD)' AUTH_USERS_ADDR=localhost:55052; RC=$$?; kill $$PF $$PF_USERS; exit $$RC

## k8s-down:     delete the namespace (and the database data) from the local cluster
k8s-down:
	kubectl delete namespace $(K8S_NAMESPACE) --ignore-not-found

## k8s-publish: build the images for linux/amd64 and push them to ghcr.io (REGISTRY=<github account> TAG=<tag>)
k8s-publish:
	@test -n "$(REGISTRY)" -a -n "$(TAG)" || { echo "usage: make k8s-publish REGISTRY=<github account> TAG=<tag>"; exit 1; }
	./deploy/k8s/publish-images.sh $(REGISTRY) $(TAG)

## k8s-vps-apply: deploy to the server cluster of the current kubectl context (REGISTRY=<account> TAG=<tag> HOST=<games.example.com>), see deploy/k8s/vps/README.md
k8s-vps-apply:
	@test -n "$(REGISTRY)" -a -n "$(TAG)" -a -n "$(HOST)" || { echo "usage: make k8s-vps-apply REGISTRY=<github account> TAG=<tag> HOST=<games.example.com>"; exit 1; }
	kubectl apply -f deploy/k8s/vps/namespace.yaml
	kubectl -n $(K8S_NAMESPACE) delete job catalog-migrate users-migrate auth-migrate --ignore-not-found # Jobs are immutable: rerun the migrations
	kubectl kustomize deploy/k8s/vps | sed -e 's|ghcr.io/REGISTRY/|ghcr.io/$(REGISTRY)/|g' -e 's|:TAG$$|:$(TAG)|' -e 's|GAMES_HOST|$(HOST)|g' | kubectl apply -f -

## web-install: install the dependencies of the page (web/, needs Node, see web/.nvmrc)
web-install:
	cd web && npm ci

## web-dev:      the page with hot reload on http://localhost:5173; /v1 goes to the gateway on :8080 (needs `make start` or a running gateway)
web-dev:
	cd web && npm run dev

## web-test:     unit tests of the page (Vitest) and the type check
web-test:
	cd web && npm run typecheck && npm test

## web-lint:     ESLint and Prettier check of the page
web-lint:
	cd web && npm run lint

## web-build:    build the page into web/dist
web-build:
	cd web && npm run build

## web-e2e:      browser tests of the page (Playwright; needs `make start`; the gateway runs with high rate limits during the run and gets the normal ones back after it)
web-e2e:
	docker compose -f docker-compose.yml -f docker-compose.e2e.yml up -d --wait gateway
	status=0; . .local/seed.env && (cd web && E2E_DEMO_PASSWORD="$$AUTH_SEED_DEMO_PASSWORD" E2E_ADMIN_PASSWORD="$$AUTH_SEED_ADMIN_PASSWORD" npm run test:e2e) || status=$$?; \
		docker compose up -d --wait gateway; exit $$status
