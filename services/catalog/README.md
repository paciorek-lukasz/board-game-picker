# Catalog service

gRPC service that stores and serves the board game catalog. Data lives in its own PostgreSQL database; the service is an independent Go module (`services/catalog/go.mod`).

## API

Defined in [`proto/catalog`](../../proto/catalog) (`catalog.CatalogService`):

| RPC | Description |
|---|---|
| `GetGame` | one game by id |
| `GetGames` | list with filters, sorting and paging |
| `AddGame` | create a game |
| `UpdateGame` | partial update: only fields set in the request change |
| `DeleteGame` | delete a game by id |

`GetGames` request fields. All filters are optional and combined with AND:

- `name_contains`: case-insensitive fragment of the game name
- `types`: game type is one of the listed values (`boardgame`, `boardgameexpansion`)
- `min_players`: the game supports **at least** this many players (its `max_players` >= value)
- `max_players`: the game supports **at most** this many players (its `min_players` <= value)
  (games whose player counts are unknown never match either of the two)
- `playing_time_max`: the game fits within this many minutes (uses `max_play_time`, or `playing_time` when missing; games with no time data are excluded)
- `min_age`: the game's minimum age is <= value
- `mechanics`: the game must have **all** listed mechanics
- `categories`: the game must have **at least one** of the listed categories
- `min_bayes_average`: Bayes average rating >= value
- `min_users_rated`: number of ratings >= value
- `sort_by`: `RANK` (best rank first when ascending), `BAYES_AVERAGE`, `AVERAGE`, `USERS_RATED`, `YEAR_PUBLISHED`, `NAME` or `PLAYING_TIME` (default: by id). Games with no data for the sorted attribute (e.g. no rank) are always listed last, in both directions; ties are broken by id
- `sort_order`: `ASC` or `DESC`
- `limit`: page size (default 50, max 500)
- `offset`: number of games to skip

The response has `games` (the requested page) and `total` (the number of **all** games matching the filters, ignoring `limit` and `offset`, so clients can page through the results).

### Errors

Clients only get a fixed, safe message; the full cause (SQL text, hosts, ...) is written to the server log.

| Code | When |
|---|---|
| `InvalidArgument` | missing/invalid id, empty name |
| `NotFound` | game does not exist |
| `AlreadyExists` | a game with this name already exists (names are unique) |
| `DeadlineExceeded` / `Canceled` | request timed out / was canceled |
| `Internal` | anything else (including recovered panics) |

The server also exposes the standard gRPC health service (`grpc.health.v1.Health`). Server reflection is **off by default** (it reveals the whole API to anyone who can reach the port) and is enabled for local development by `make run` and `docker-compose.yml` (see `CATALOG_GRPC_REFLECTION` below).

## Configuration

Environment variables (prefix `CATALOG_`):

| Variable | Default | Description |
|---|---|---|
| `CATALOG_DB_HOST` | **required** | PostgreSQL host |
| `CATALOG_DB_PORT` | `5432` | PostgreSQL port |
| `CATALOG_DB_NAME` | **required** | database name |
| `CATALOG_DB_USER` | **required** | database user (secret) |
| `CATALOG_DB_PASSWORD` | **required** | database password (secret) |
| `CATALOG_DB_SSLMODE` | `disable` | PostgreSQL `sslmode` (`disable`, `require`, `verify-full`, ...) |
| `CATALOG_GRPC_ADDR` | `:50051` | address to listen on |
| `CATALOG_GRPC_REFLECTION` | `false` | `true` enables gRPC server reflection (used by `grpcurl` without a `.proto`) |
| `CATALOG_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |

Host, port, name and sslmode are plain settings (a Kubernetes `ConfigMap` or `value:`), while user and password are meant to come from a Kubernetes `Secret` (`secretKeyRef`). The connection URL is built in code, so special characters in the password need no manual escaping.

Logs are JSON lines on stderr (one line per gRPC call: method, code, duration, and the full error if any).

## Local development

Requirements: Go, Docker (with Compose).

```sh
cd services/catalog
make db-up      # PostgreSQL 16 in Docker, waits until healthy
make migrate    # create the schema (migrations/)
make seed       # load ~10k sample games from fixtures/games_fixture.json (optional)
make run        # start the service on :50051
```

(From the repository root use `make -C services/catalog <target>`.)

Try it with [grpcurl](https://github.com/fullstorydev/grpcurl) (`brew install grpcurl`; reflection is enabled by `make run` and compose, so no `.proto` is needed):

```sh
grpcurl -plaintext localhost:50051 list
grpcurl -plaintext localhost:50051 grpc.health.v1.Health/Check

grpcurl -plaintext -d '{"type":"boardgame","name":"Catan","min_players":3,"max_players":4}' \
  localhost:50051 catalog.CatalogService/AddGame
grpcurl -plaintext -d '{"name_contains":"cat","min_players":3}' \
  localhost:50051 catalog.CatalogService/GetGames
grpcurl -plaintext -d '{"id":1}' localhost:50051 catalog.CatalogService/GetGame
```

### Make targets

Run `make help`:

| Target | Description |
|---|---|
| `db-up` / `db-down` | start / stop local PostgreSQL (data is kept in a Docker volume) |
| `db-reset` | stop PostgreSQL and **delete** its data |
| `migrate` / `migrate-down` | apply all migrations / revert the last one |
| `docker-build` | build the `catalog:dev` image |
| `k8s-up` | build the images and deploy PostgreSQL, migrations and the service to the local Kubernetes cluster |
| `k8s-seed` | load the sample games into the cluster's PostgreSQL |
| `k8s-forward` / `k8s-logs` | forward `localhost:50051` to the service / follow its logs |
| `k8s-down` | delete the namespace (and the database data) from the local cluster |
| `up` / `logs` | start PostgreSQL and the catalog container / follow its logs |
| `seed` | load sample games from `fixtures/games_fixture.json` (needs `migrate`) |
| `run` | run the service locally |
| `test` | run unit tests |

The Make defaults match `docker-compose.yml`; override them like `make run CATALOG_GRPC_ADDR=:9000` or `make run CATALOG_DB_HOST=db.local`.

### Running in containers

The service has a multi-stage [Dockerfile](Dockerfile) (build on `golang:1.26-alpine`, run on `distroless/static:nonroot`, ~27 MB, non-root user). It must be built from the **repository root**, because the service needs `proto/`:

```sh
make docker-build   # docker build -f Dockerfile -t catalog:dev ../..
make db-up migrate seed
make up             # PostgreSQL + the catalog container (port 50051)
make logs           # follow the container logs
```

`docker-compose.yml` passes the `CATALOG_DB_*` variables to the container (`CATALOG_DB_HOST=postgres`). The image has no shell, so use `grpcurl` from the host to talk to it. Port 50051 is shared with `make run`, so run one or the other.

### Sample data

`make seed` runs [`fixtures/seed`](../../fixtures/seed) (a separate Go module) which loads `fixtures/games_fixture.json` (9928 games, unique names) into the database:

- it is **idempotent**: games are upserted by id, so running it again does not create duplicates;
- it runs in a single transaction: if anything fails, nothing is written;
- after loading it moves the `id` sequence past the largest fixture id, so `AddGame` keeps working (new games get ids above 10000);
- it fails with a clear message if a game with the same **name** but a different id already exists (names are unique).

It uses the same `CATALOG_DB_*` variables as the service, and the Make defaults match `docker-compose.yml`.

## Kubernetes

Manifests are in [`deploy/k8s`](deploy/k8s) and built with kustomize (`kubectl apply -k`, no extra tools):

- `base/`: environment-independent description: a `Deployment` (gRPC health probes, non-root, read-only root filesystem, dropped capabilities, memory limit), a `Service`, a one-off migration `Job` (image `catalog-migrate`, which contains `migrations/`) and the non-secret settings as a `ConfigMap`. Defaults are production-safe: `CATALOG_DB_SSLMODE=require`, gRPC reflection off.
- `overlays/local/`: for a local cluster: the `catalog` namespace, a single-node PostgreSQL `StatefulSet`, a throw-away `catalog-db` Secret (`catalog` / `catalog`), the `dev` image tags with `imagePullPolicy: IfNotPresent`, `sslmode=disable` and reflection on.

### Local cluster

With Docker Desktop: *Settings → Kubernetes → Enable Kubernetes*. The cluster sees images built with the local Docker, so there is no registry.

```sh
make k8s-up        # builds catalog:dev and catalog-migrate:dev, deploys, waits for the migrations
make k8s-seed      # optional: load the sample games
make k8s-forward   # in another terminal: localhost:50051 -> the service (use grpcurl as above)
make k8s-logs
make k8s-down      # removes everything, including the database data
```

`make k8s-up` can be run again: it re-runs the migration Job (a no-op when nothing changed) and rolls out new images. On the very first deploy you will see a few failed `catalog-migrate` pods and restarts of the `catalog` pod: PostgreSQL is still starting, the Job retries (`backoffLimit: 6`) and the service exits when it cannot ping the database, so Kubernetes starts it again until PostgreSQL is ready.

## Production notes

The target is a small k3s server where RAM matters. Nothing here is specific to k3s: it is plain Kubernetes, so the same manifests work on any distribution (k3s ships with Traefik and a `local-path` storage class, neither is needed by this service).

There is no production overlay in the repository yet, because it depends on the registry and the database you use. Create one next to `overlays/local` that includes `../../base` and provides:

- **The `catalog-db` Secret** with three keys, created by you and never committed (`kubectl create secret generic catalog-db -n <ns> --from-literal=username=... --from-literal=password=... --from-literal=database-url=...`):
  - `username` and `password`: used by the service (read as `CATALOG_DB_USER` and `CATALOG_DB_PASSWORD`);
  - `database-url`: the same credentials as one URL, `postgres://USER:PASSWORD@HOST:5432/DB?sslmode=require`, used only by the migration Job (golang-migrate takes a URL). **The password in it must be URL-encoded**, e.g. `python3 -c "import urllib.parse; print(urllib.parse.quote('p@ss/w:rd', safe=''))"`. The service itself needs no encoding.
- **The database settings** (`CATALOG_DB_HOST`, and `CATALOG_DB_PORT` / `CATALOG_DB_NAME` if they differ) through a `configMapGenerator` entry with `behavior: merge`. Keep `CATALOG_DB_SSLMODE=require` (or stricter if your database setup provides the CA certificate, which is not covered here). Use an external or operator-managed PostgreSQL; the in-cluster `StatefulSet` in `overlays/local` is for development only.
- **The images.** Build both from the repository root (`docker build -f services/catalog/Dockerfile -t REGISTRY/catalog:TAG .` and the same with `--target migrate` for `REGISTRY/catalog-migrate:TAG`), push them to a registry the server can pull from (or import them into k3s), and set them with `images:` in the overlay. Add `imagePullSecrets` for a private registry.

Also:

- **Migrations** run as the `catalog-migrate` Job before (or together with) the rollout of the service. A Job cannot be changed once created (it is deleted automatically an hour after it finishes), so before deploying a new image run `kubectl -n <ns> delete job catalog-migrate --ignore-not-found`, otherwise `kubectl apply` fails on the existing Job; `make k8s-up` does this for the local cluster. Keep the `sslmode` in `database-url` the same as `CATALOG_DB_SSLMODE`: the service reads the ConfigMap, the Job only reads the URL. Do not seed production: `make seed` and `k8s-seed` are for sample data only.
- **Memory.** The service uses about 7 MiB idle and about 20 MiB after pages of 500 games (measured on the 9.9k-game catalog). The Deployment requests 16 MiB and is limited to 64 MiB, with `GOMEMLIMIT=48MiB` so the Go GC stays under the limit. There is no CPU limit on purpose (a limit only causes throttling). Raise the numbers if the catalog or the page size grows.
- **gRPC reflection stays off** (`CATALOG_GRPC_REFLECTION=false`, the default): it describes the whole API to anyone who can reach the port.
- **Probes** are native gRPC probes on the standard health service (Kubernetes 1.24+), which k3s supports.
- **Logs** are JSON on stderr: `kubectl logs deploy/catalog`. Clients only ever see short, safe error messages; the details are in these logs.
- **Not included yet:** an Ingress or gateway in front of the service, NetworkPolicies, autoscaling, a PodDisruptionBudget and TLS for gRPC. They belong to the rollout of the other services.

## Project layout

```
services/catalog/
├── cmd/catalog/            # main: config, wiring, graceful shutdown
├── internal/
│   ├── domain/             # domain models
│   ├── games/              # service (validation, error mapping)
│   ├── repository/         # repository interface and filters
│   │   └── postgres/       # PostgreSQL implementation (pgx)
│   └── transport/rpc/      # gRPC server, mappers, interceptors
├── migrations/             # SQL migrations (golang-migrate format)
├── Dockerfile              # service image and `migrate` image (build context: repo root)
├── deploy/k8s/             # Kubernetes manifests (kustomize: base + overlays/local)
├── docker-compose.yml      # local PostgreSQL, catalog container, migrate tool
└── Makefile
```

## Tests

```sh
make test               # unit tests
make test-integration   # integration tests, need Docker
```

The sample-data loader has its own tests (`cd ../../fixtures/seed && go test ./...`).

Unit tests cover the service, the PostgreSQL query building and error translation, the gRPC server and the interceptors.

Integration tests (build tag `integration`, in `internal/repository/postgres`) start a real PostgreSQL 16 with [testcontainers](https://golang.testcontainers.org/), create the schema from `migrations/` and check, against known data: the migration (up, down, up, and that the repository's columns match the schema), every `GetGames` filter, sorting, paging and `total`, and the add / get / update / delete lifecycle (not found, unique names, unknown values stored as `NULL`). `make test-integration` sets `CGO_ENABLED=0`, which testcontainers does not need and which avoids linker problems with some macOS SDKs.

### Query performance

Checked with `EXPLAIN ANALYZE` on the 9928 seeded games (PostgreSQL 16): typical `GetGames` queries run in about 1-3 ms. Notes:

- The GIN indexes on `mechanics` and `categories` and the trigram index on `name` are usable by the queries (the planner still prefers a sequential scan on a table this small, so the indexes start to matter as the catalog grows). The filters compare the bare columns on purpose: wrapping them in a function such as `coalesce(...)` makes the GIN indexes unusable.
- `GetGames` runs its two queries (the page and the total) in one read-only `REPEATABLE READ` transaction, so they see the same data.
