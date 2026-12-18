# Catalog service

gRPC service that stores and serves the board game catalog. Data lives in its own PostgreSQL database; the service is an independent Go module (`services/catalog/go.mod`).

## API

Defined in [`proto/catalog`](../../proto/catalog) (`catalog.CatalogService`):

| RPC | Description |
|---|---|
| `GetGame` | one game by id |
| `GetGames` | list with filters, sorting and paging |
| `GetGameAttributes` | the categories and mechanics a game may have |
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
- `ids`: only these games (at most 500, each greater than 0); unknown ids are skipped, repeated ids give the game once; set `limit` to at least the number of ids
- `mechanics`: the game must have **all** listed mechanics
- `categories`: the game must have **at least one** of the listed categories
- `min_bayes_average`: Bayes average rating >= value
- `min_users_rated`: number of ratings >= value
- `sort_by`: `RANK` (best rank first when ascending), `BAYES_AVERAGE`, `AVERAGE`, `USERS_RATED`, `YEAR_PUBLISHED`, `NAME` or `PLAYING_TIME` (default: by id). Games with no data for the sorted attribute (e.g. no rank) are always listed last, in both directions; ties are broken by id
- `sort_order`: `ASC` or `DESC`
- `limit`: page size (0 = default 50, at most 500; a negative or bigger value is rejected)
- `offset`: number of games to skip (a negative value is rejected)

The response has `games` (the requested page) and `total` (the number of **all** games matching the filters, ignoring `limit` and `offset`, so clients can page through the results).

### Categories and mechanics

Only the values listed by `GetGameAttributes` are accepted, spelled exactly so (case included): the `categories` and `mechanics` of `GetGames`, `AddGame` and `UpdateGame` are checked and any other value is rejected. The lists live in the tables `game_categories` and `game_mechanics` and hold the real categories and mechanics of BoardGameGeek that the sample games use (84 and 181 values, migration `000004`; `000003` had 20 and 18 simplified ones); a new value needs a new migration. The `seed` command checks the fixture against the same tables.

### Errors

Clients only get a fixed, safe message; the full cause (SQL text, hosts, ...) is written to the server log.

| Code | When |
|---|---|
| `InvalidArgument` | missing/invalid id, empty name, bad `limit`, `offset` or `ids`, unknown category or mechanic (list problems carry `google.rpc.BadRequest` details) |
| `NotFound` | game does not exist |
| `AlreadyExists` | a game with this name already exists (names are unique) |
| `DeadlineExceeded` / `Canceled` | request timed out / was canceled |
| `ResourceExhausted` | the service already serves `CATALOG_MAX_IN_FLIGHT` requests; nothing was read or written, try again in a moment (the services that call it do, on their own) |
| `Internal` | anything else (including recovered panics) |

The server also exposes the standard gRPC health service (`grpc.health.v1.Health`). Server reflection is **off by default** (it reveals the whole API to anyone who can reach the port) and is enabled for local development by `make run` and the root `docker-compose.yml` (see `CATALOG_GRPC_REFLECTION` below).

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
| `CATALOG_MAX_IN_FLIGHT` | `200` | requests served at the same time; further ones are rejected at once (at least 1). The health check is not counted; rejections are logged at `debug` level only |

Host, port, name and sslmode are plain settings (a Kubernetes `ConfigMap` or `value:`), while user and password are meant to come from a Kubernetes `Secret` (`secretKeyRef`). The connection URL is built in code, so special characters in the password need no manual escaping.

Logs are JSON lines on stderr (one line per gRPC call: method, code, duration, and the full error if any).

## Local development

Requirements: Go, Docker (with Compose). The database always runs in Docker: one PostgreSQL container shared by all services, with a separate database and role per service (`catalog`/`catalog`, ...). It is defined in the repository root ([`docker-compose.yml`](../../docker-compose.yml)) and managed with the root [`Makefile`](../../Makefile). The service runs either as a process on your machine (option A) or as a container (option B).

Database and migration targets (`db-up`, `db-down`, `db-reset`, `createdb`, `migrate-catalog`) are run **from the repository root**; service targets (`seed`, `run`, `up`, `logs`, tests) from `services/catalog` or with `make -C services/catalog <target>`.

### Starting

**Option A: service on your machine** (fast edit-and-rerun while developing):

```sh
make db-up migrate-catalog       # (repository root) PostgreSQL 16 in Docker, waits until healthy, then creates the schema; safe to repeat
cd services/catalog
make seed       # load the 2000 sample games from fixtures/games_fixture.json (optional)
make run        # start the service in this terminal, on :50051
```

`make run` keeps running in the foreground, so use a second terminal for everything else. Logs are printed in the same terminal.

**Option B: service in a container** (closest to how it will run in production):

```sh
make db-up migrate-catalog   # (repository root) as above
cd services/catalog
make seed                    # optional
make up                      # builds the image, starts PostgreSQL + the catalog container, in the background
make logs                    # follow the service logs (Ctrl+C stops following, not the service)
```

Run `make migrate-catalog` before `make up`: without the schema the service starts, but every query fails. Options A and B both listen on port 50051, so run only one of them at a time.

Check that it works: `grpcurl -plaintext localhost:50051 grpc.health.v1.Health/Check` should answer `SERVING` (more examples in "Trying it" below).

### Trying it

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

### Stopping and cleaning up

| What | Command | Effect on the database data |
|---|---|---|
| Stop the service started with `make run` | `Ctrl+C` in its terminal (graceful: finishes running calls, logs `shutting down`) | none |
| Stop only the service container (option B) | `docker compose stop catalog` (from the repository root) | none |
| Stop everything (PostgreSQL and the catalog container), from the repository root | `make db-down` | **kept** in the Docker volume `board-game-picker_pgdata`; the next `make db-up` has the same games |
| Stop everything and wipe the databases of **all** services, from the repository root | `make db-reset` | **deleted**: after the next `make db-up` run `make migrate-catalog` (and `make seed`) again |

Things to know:

- `make db-down` and `make db-reset` do not stop a service started with `make run` (it is just a process on your machine): stop it with `Ctrl+C`. If the database goes away while it is running, requests fail until the database is back (the connection pool reconnects by itself).
- Stopping a container in Docker Desktop (or removing it with the trash icon) does **not** delete the data volume. Remove it in *Volumes*, or with `make db-reset`.
- `make db-up` (root) starts only PostgreSQL and makes sure the per-service databases exist. `make up` (in `services/catalog`) starts PostgreSQL and the service.
- Before the shared PostgreSQL existed, the catalog had its own compose project `catalog` with the volume `catalog_catalog-pgdata`. If you still have it, stop the old containers (`docker compose -p catalog down`) and remove the volume (`docker volume rm catalog_catalog-pgdata`); the data now lives in `board-game-picker_pgdata` and has to be recreated with `make migrate-catalog` and `make seed`.
- Stopped containers use no memory. The images and the build cache stay on disk until you remove them: `docker image rm catalog:dev board-game-picker-catalog` for our images, `docker builder prune` for the build cache (can be a few GB), `docker system df` to see what takes space. Avoid `docker system prune -a --volumes`: it removes everything that is not in use, also for your other projects.
- The Kubernetes setup (see below) is separate: it has its own database and its own commands (`make k8s-up` / `make k8s-down`). It does not share data with the commands in this section.

### What runs where

| Part | Option A (`make run`) | Option B (`make up`) |
|---|---|---|
| PostgreSQL | container `board-game-picker-postgres-1` (port 5432, shared with the other services) | the same |
| Catalog service | a process on your machine (visible in Activity Monitor, **not** in Docker Desktop) | container `board-game-picker-catalog-1` (port 50051) |
| Migrations | one-off container started by `make migrate-catalog` (root), gone when it finishes | the same |

In Docker Desktop the containers are grouped in the project `board-game-picker`. Checking resource use: `docker stats --no-stream board-game-picker-postgres-1` (or `board-game-picker-catalog-1`), or the *Stats* tab of a container. For the process of option A use `ps -o rss= -p "$(lsof -ti tcp:50051 -sTCP:LISTEN)"` (resident memory in KB; the process that listens on the port is the service, not `go run`).

### Troubleshooting

- **`address already in use` on port 50051:** another copy of the service is running (option A and B at the same time, or a forgotten process). Find it with `lsof -nP -iTCP:50051 -sTCP:LISTEN`, then stop it with `Ctrl+C` or `docker compose stop catalog`.
- **Port 5432 is taken:** another PostgreSQL runs on your machine. Stop it, or change the port mapping in the root `docker-compose.yml` and `CATALOG_DB_PORT` (see Configuration).
- **`connection refused` or `ping database` error when starting:** PostgreSQL is not up yet or not running. Run `make db-up` (in the repository root) and try again.
- **`database "catalog" does not exist` or `role "catalog" does not exist`:** the data volume was created before the per-service databases. Run `make createdb` in the repository root (`make db-up` does it too).
- **Empty results or `relation "games" does not exist`:** the schema or the data is missing. Run `make migrate-catalog` (root) and `make seed`.
- **The catalog container (option B) restarts or disappears under load:** it has a hard 64 MB memory limit (`mem_limit` in the root `docker-compose.yml`, like in Kubernetes); check `docker inspect board-game-picker-catalog-1 --format '{{.State.OOMKilled}}'` and raise the limit if it says `true`. The PostgreSQL container has no limit.

### Make targets

Run `make help`:

| Target | Description |
|---|---|
| `db-up` / `db-down` (root) | start / stop the shared local PostgreSQL (data is kept in a Docker volume); `db-up` also creates missing service databases |
| `db-reset` (root) | stop PostgreSQL and **delete** its data (all services) |
| `createdb` (root) | create the per-service databases and roles if missing |
| `migrate-catalog` / `migrate-down-catalog` (root) | apply all catalog migrations / revert the last one |
| `docker-build` | build the `catalog:dev` image |
| `k8s-up` | build the images and deploy PostgreSQL, migrations and the service to the local Kubernetes cluster |
| `k8s-seed` | load the sample games into the cluster's PostgreSQL |
| `k8s-forward` / `k8s-logs` | forward `localhost:50051` to the service / follow its logs |
| `k8s-down` | delete the namespace (and the database data) from the local cluster |
| `up` / `logs` | start PostgreSQL and the catalog container / follow its logs |
| `seed` | load sample games from `fixtures/games_fixture.json` (needs `migrate-catalog` in the root) |
| `run` | run the service locally |
| `test` | run unit tests |

The Make defaults match the root `docker-compose.yml`; override them like `make run CATALOG_GRPC_ADDR=:9000` or `make run CATALOG_DB_HOST=db.local`.

### Running in containers

The service has a multi-stage [Dockerfile](Dockerfile) (build on `golang:1.26-alpine`, run on `distroless/static:nonroot`, ~27 MB, non-root user). It must be built from the **repository root**, because the service needs `proto/`. `make docker-build` builds the `catalog:dev` image by hand; `make up` (option B under "Starting") builds and starts it for you.

The root `docker-compose.yml` passes the `CATALOG_DB_*` variables to the container (`CATALOG_DB_HOST=postgres`). The image has no shell, so use `grpcurl` from the host to talk to it.

### Sample data

`make seed` runs [`fixtures/seed games`](../../fixtures/seed) (a separate Go module) which loads `fixtures/games_fixture.json` (2000 games with real attributes, unique names, see [`fixtures/build`](../../fixtures/build/README.md)) into the database:

- it is **idempotent**: games are upserted by id, so running it again does not create duplicates;
- it runs in a single transaction: if anything fails, nothing is written;
- after loading it moves the `id` sequence past the largest fixture id, so `AddGame` keeps working (new games get ids above 2000);
- it fails with a clear message if a game with the same **name** but a different id already exists (names are unique);
- it only adds and updates: after the sample catalog changed (it had 9928 games with random attributes before), reset the local database with `make db-reset` and load it again, or the old games stay.

It uses the same `CATALOG_DB_*` variables as the service, and the Make defaults match the root `docker-compose.yml`.

## Kubernetes

Manifests are in [`deploy/k8s`](deploy/k8s) and built with kustomize (`kubectl apply -k`, no extra tools):

- `base/`: environment-independent description: a `Deployment` (gRPC health probes, non-root, read-only root filesystem, dropped capabilities, memory limit), a `Service`, a one-off migration `Job` (image `catalog-migrate`, which contains `migrations/`) and the non-secret settings as a `ConfigMap`. Defaults are production-safe: `CATALOG_DB_SSLMODE=require`, gRPC reflection off.
- `overlays/local/`: for a local cluster: the `catalog` namespace, a single-node PostgreSQL `StatefulSet`, a throw-away `catalog-db` Secret (`catalog` / `catalog`), the `dev` image tags with `imagePullPolicy: IfNotPresent`, `sslmode=disable` and reflection on.

The catalog can run alone (this section) or together with the other services: `make k8s-up` in the repository root deploys the whole system into the `board-game-picker` namespace with **one** shared PostgreSQL (see the [users README](../users/README.md#kubernetes)). The two setups are independent (different namespaces and databases); `make k8s-forward` and `make k8s-logs` below belong to the catalog-only setup, in the shared one use `kubectl -n board-game-picker port-forward svc/catalog 50051:50051` and `kubectl -n board-game-picker logs deploy/catalog -f`.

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
- **Memory.** The service uses about 7 MiB idle. The Deployment requests 16 MiB and is limited to 64 MiB, with `GOMEMLIMIT=48MiB` (compose sets the same) so the Go GC stays under the limit. There is no CPU limit on purpose (a limit only causes throttling). Measured with `loadtest/limits.sh` on 6 CPUs and the 9.9k-game catalog, each point one run of 10 s from a fresh container:

  | Call | Requests at once | peak memory | |
  |---|---|---|---|
  | `GetGames`, 500 games | 100 | 60 MiB | 730 requests/s, all answered |
  | `GetGames`, 500 games | 500 and 2 000 (flood) | 51-60 MiB | over `CATALOG_MAX_IN_FLIGHT` rejected |
  | `GetGame` | 4 000 (flood) | 43-48 MiB | over the limit rejected |

  Nothing was killed, but with pages of 500 games the margin under 64 MiB can be only 4 MiB, so raise the memory if the data or the load grows. Without the limit of requests in flight, 2 000 such pages at once ended mostly in `DeadlineExceeded`.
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

Checked with `EXPLAIN ANALYZE` on the 9928 games of the earlier sample catalog (it has 2000 now; not measured again) (PostgreSQL 16): typical `GetGames` queries run in about 1-3 ms. Notes:

- The GIN indexes on `mechanics` and `categories` and the trigram index on `name` are usable by the queries (the planner still prefers a sequential scan on a table this small, so the indexes start to matter as the catalog grows). The filters compare the bare columns on purpose: wrapping them in a function such as `coalesce(...)` makes the GIN indexes unusable.
- The listings sorted by `bayes_average`, `average` or `users_rated` in descending order ("best first") are served by indexes whose expressions are exactly those of `ORDER BY` (migration `000002`): PostgreSQL reads the games in the requested order and stops after the first page, about 0.05 ms instead of 2-30 ms. The ascending order and the sort by rank still sort the matching games. The same migration adds statistics on the filter expressions (`create statistics`): without them the planner estimated 17 matching games instead of about 3,000 and preferred to scan and sort the whole table. A test runs the real planner on 10,000 generated games to keep it that way. The `total` (`count(*)`) still scans the table, about 2 ms.
- `GetGames` runs its two queries (the page and the total) in one read-only `REPEATABLE READ` transaction, so they see the same data.
