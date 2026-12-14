# Users service

gRPC service that stores user profiles and their game shelves. Data lives in its own PostgreSQL database; the service is an independent Go module (`services/users/go.mod`).

A user is a **public profile** (username, display name, bio, country) plus a **shelf**: the games the user owns or wants. Credentials, e-mail and roles are not here: they belong to a future `auth` service, and who may call which RPC (for example, that only administrators list all users) is decided by the gateway and `auth`, not by this service.

## API

Defined in [`proto/users`](../../proto/users) (`users.UsersService`):

| RPC | Description |
|---|---|
| `GetUsers` | list users with filters, sorting and paging |
| `GetUser` | one user by id or username, optionally with a page of the shelf |
| `AddUser` | create a user |
| `UpdateUser` | partial update: only the fields set in the request change |
| `DeleteUser` | **archive** the user (`is_active = false`); the profile and the shelf are kept |
| `GetShelf` | a page of a user's shelf, whole or one section |
| `AddToShelf` | put a game into a section, or change the item that is already there |
| `RemoveFromShelf` | take a game off the shelf |

A user is addressed by a selector, `id` or `username` (usernames are compared case-insensitively).

### Input rules

The service **never changes what the client sent**: nothing is trimmed or normalised. A value that breaks a rule is rejected with `InvalidArgument` and a message that says what is wrong, so the client can fix it.

- `username`: 3-32 characters, ASCII letters, digits, `_`, `.` and `-`; no whitespace anywhere. Unique, case-insensitively (`Anna` and `anna` are the same user). Only ASCII, so that look-alike letters of other alphabets cannot be used to impersonate someone.
- `display_name` and `country`: up to 100 characters, one line (no control characters, and no Unicode line or paragraph separators U+2028/U+2029), no whitespace at either end. `country` is free text.
- `bio`: up to 1000 characters, may have several lines.
- All text must be valid UTF-8 with no control characters (`bio` and shelf `notes` may contain `\n`, `\r` and `\t`). Lengths are counted in characters, not bytes. Updating a field to `""` clears it.
- A username in a **lookup** (`GetUser`, `UpdateUser`, `DeleteUser`, the shelf RPCs) is used exactly as given: the registration rules may change over time, and an account made under older rules must stay findable. A name that does not exist, however odd, is `NotFound`. Only malformed input is rejected (empty, not UTF-8, a NUL byte, longer than 100 characters).

### Listing users

`GetUsers` request fields. All filters are optional and combined with AND (values are used exactly as given):

- `username_contains`: case-insensitive fragment of the username, up to 32 characters
- `countries`: the country is one of the listed values (up to 20 values; `""` matches users without a country)
- `is_active`: unset = all users, `true` = active only, `false` = archived only
- `sort_by`: `USERNAME` (case-insensitive) or `JOINED_AT` (default: by id); `sort_order`: `ASC` or `DESC`
- `limit`: page size (default 50, max 500); `offset`: number of users to skip

The response has `users` and `total` (all users matching the filters, ignoring `limit` and `offset`).

### The shelf

- A game is in **exactly one section**: `owned` or `wishlist`. `AddToShelf` with another section moves the game.
- `AddToShelf` merges: a field left out keeps the stored value (a new item starts without it); `notes: ""` and `rating: 0` clear it. `rating` is 1-10, `notes` up to 1000 characters.
- `added_at` is when the game **entered its current section**: it changes when the game moves between sections (a wishlist game that becomes owned gets a new time) and stays when only the rating or notes change.
- `GetShelf` is paged (default 50, max 500), newest first (ties by game id), and the `total` counts the whole section(s). The shelf has no size limit, so clients page through it.
- `GetUser` with `include_shelf` embeds one page of the shelf in `user.shelf` (`shelf_limit`, `shelf_offset`) and returns `shelf_total`. The user, the page and the total are read in one snapshot. Without `include_shelf` the shelf is not read at all.
- `RemoveFromShelf` and `DeleteUser` are idempotent: the response says whether anything changed (`removed` / `deleted`).

### Errors

Clients only get a fixed, safe message; the full cause (SQL text, hosts, ...) is written to the server log.

| Code | When |
|---|---|
| `InvalidArgument` | a value breaks an input rule; nothing to update; unknown section or sort value; for `AddToShelf` also: the game does not exist in the catalog |
| `NotFound` | no such user |
| `AlreadyExists` | the username is taken (case-insensitively) |
| `FailedPrecondition` | the user is archived (changing the shelf of an archived user, including `RemoveFromShelf`) |
| `ResourceExhausted` | the service already serves `USERS_MAX_IN_FLIGHT` requests; nothing was read or written, try again in a moment (the services that call it do, on their own) |
| `Unavailable` | `AddToShelf` could not ask the catalog (it is down, timed out, or the circuit breaker is open); nothing was stored, so the call can be repeated |
| `DeadlineExceeded` / `Canceled` | request timed out / was canceled |
| `Internal` | anything else (including recovered panics, and a catalog answer that is not an outage, such as a rejected call: the details are only in the logs) |

**Archived users.** `DeleteUser` keeps the profile and the shelf. The shelf of an archived user can still be read, but it is read-only: `AddToShelf` and `RemoveFromShelf` fail with `FailedPrecondition`. Archiving is not final: `UpdateUser` can edit an archived profile and restore it with `is_active = true`, after which the shelf can be changed again.

When `AddToShelf` finds that the game does not exist, it also checks the user and lists **every** problem in the error details (`google.rpc.BadRequest`, fields `user` and `item.game_id`); the status code is the most important of them (`NotFound`, then `FailedPrecondition`, then `InvalidArgument`).

The server also exposes the standard gRPC health service (`grpc.health.v1.Health`). Server reflection is **off by default** (it reveals the whole API to anyone who can reach the port) and is enabled for local development by `make run` and the root `docker-compose.yml`.

### Dependency on the catalog

Only `AddToShelf` calls another service: it asks `catalog.GetGame` whether the game exists. Reads never call the catalog, and a game later removed from the catalog stays on the shelves (the data is in separate databases, so there is no foreign key). The call to the catalog:

- has a **timeout** (`USERS_CATALOG_TIMEOUT`, 2 s) that covers the retries;
- is **retried** up to 3 times when the catalog answers `Unavailable` (waits of 50-200 ms with jitter; it is a read, so it is safe to repeat). Answers such as "not found" are never retried;
- goes through a **circuit breaker**: after at least 5 calls in 30 s with at least 60% failures it opens and `AddToShelf` fails at once with `Unavailable`, instead of waiting for the timeout on a dead service; after 30 s it lets trial calls through and closes again when they succeed. Only failures of the catalog itself count (`Unavailable`, timeouts, `Internal`), a missing game or a bad request does not. Every state change is logged. A catalog answer that is not an outage (for example `PermissionDenied`, a sign of a configuration mistake) is not worth repeating: `AddToShelf` returns `Internal` and the details stay in the log;
- uses a **lazy connection**: `users` starts without the catalog, and only `AddToShelf` answers `Unavailable` until the catalog is up.

## Configuration

Environment variables (prefix `USERS_`):

| Variable | Default | Description |
|---|---|---|
| `USERS_DB_HOST` | **required** | PostgreSQL host |
| `USERS_DB_PORT` | `5432` | PostgreSQL port |
| `USERS_DB_NAME` | **required** | database name |
| `USERS_DB_USER` | **required** | database user (secret) |
| `USERS_DB_PASSWORD` | **required** | database password (secret) |
| `USERS_DB_SSLMODE` | `disable` | PostgreSQL `sslmode` (`disable`, `require`, `verify-full`, ...) |
| `USERS_CATALOG_ADDR` | **required** | `host:port` of the catalog gRPC server |
| `USERS_CATALOG_TIMEOUT` | `2s` | limit of one catalog check, retries included |
| `USERS_CATALOG_TLS` | `false` | `true` talks TLS to the catalog (system root certificates) |
| `USERS_CATALOG_BREAKER_MIN_REQUESTS` | `5` | the breaker never opens on fewer calls than this in the window |
| `USERS_CATALOG_BREAKER_FAILURE_RATIO` | `0.6` | it opens when this share of the calls failed (above 0, at most 1) |
| `USERS_CATALOG_BREAKER_WINDOW` | `30s` | how long calls are counted before the counters are cleared |
| `USERS_CATALOG_BREAKER_OPEN_TIMEOUT` | `30s` | how long it stays open before trial calls |
| `USERS_GRPC_ADDR` | `:50052` | address to listen on |
| `USERS_GRPC_REFLECTION` | `false` | `true` enables gRPC server reflection (used by `grpcurl` without a `.proto`) |
| `USERS_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `USERS_MAX_IN_FLIGHT` | `200` | requests served at the same time; further ones are rejected at once (at least 1). The health check is not counted; rejections are logged at `debug` level only |

Invalid values (a zero timeout, a ratio outside 0-1, ...) stop the service at startup with a message that names the variable. Host, port, name and sslmode are plain settings (a Kubernetes `ConfigMap`), while user and password are meant to come from a Kubernetes `Secret`. The connection URL is built in code, so special characters in the password need no manual escaping.

Logs are JSON lines on stderr (one line per gRPC call: method, code, duration, and the full error if any).

## Local development

Requirements: Go, Docker (with Compose). The database runs in the one PostgreSQL container shared by all services, with a separate database and role per service (`users`/`users`). It is defined in the repository root ([`docker-compose.yml`](../../docker-compose.yml)) and managed with the root [`Makefile`](../../Makefile); stopping, cleaning up and troubleshooting the database work as described in the [catalog README](../catalog/README.md#local-development).

Database and migration targets (`db-up`, `db-down`, `db-reset`, `createdb`, `migrate-users`) are run **from the repository root**; service targets (`seed`, `run`, `up`, `logs`, tests) from `services/users` or with `make -C services/users <target>`.

### Starting

**Option A: service on your machine:**

```sh
make db-up migrate        # (repository root) PostgreSQL in Docker and the schemas of all services
make -C services/catalog seed run    # the catalog, in its own terminal: AddToShelf needs it
cd services/users
make seed       # load the sample users and shelves (optional)
make run        # start the service in this terminal, on :50052
```

**Option B: service in a container:**

```sh
make db-up migrate         # (repository root)
cd services/users
make seed                  # optional
make up                    # builds the image, starts PostgreSQL and the users container, on :50052
make logs
```

The container reaches the catalog at `catalog:50051` (`USERS_CATALOG_ADDR` in `docker-compose.yml`). Start it with `make -C services/catalog up`. There is no `depends_on`: without the catalog `users` still starts, and only `AddToShelf` answers `Unavailable`. Without `make migrate-users` the service starts, but every query fails.

Check that it works: `grpcurl -plaintext localhost:50052 grpc.health.v1.Health/Check` should answer `SERVING`.

### Trying it

With [grpcurl](https://github.com/fullstorydev/grpcurl) (`brew install grpcurl`; reflection is enabled by `make run` and compose):

```sh
grpcurl -plaintext localhost:50052 list
grpcurl -plaintext -d '{"limit":5,"sort_by":"USER_SORT_BY_USERNAME"}' localhost:50052 users.UsersService/GetUsers
grpcurl -plaintext -d '{"is_active":false}' localhost:50052 users.UsersService/GetUsers

# a user with a shelf of 120 games: the first page and the total
grpcurl -plaintext -d '{"username":"bigshelf.gamer","include_shelf":true,"shelf_limit":10}' \
  localhost:50052 users.UsersService/GetUser

grpcurl -plaintext -d '{"username":"Anna_K","display_name":"Anna K."}' localhost:50052 users.UsersService/AddUser
grpcurl -plaintext -d '{"username":"Anna_K","section":"SHELF_SECTION_OWNED","item":{"game_id":1,"rating":9,"notes":"great"}}' \
  localhost:50052 users.UsersService/AddToShelf
grpcurl -plaintext -d '{"username":"Anna_K","section":"SHELF_SECTION_OWNED","limit":20}' localhost:50052 users.UsersService/GetShelf
grpcurl -plaintext -d '{"username":"Anna_K"}' localhost:50052 users.UsersService/DeleteUser
```

### Make targets

Run `make help`:

| Target | Description |
|---|---|
| `db-up` / `db-down` / `db-reset` / `createdb` (root) | the shared local PostgreSQL, as in the catalog README |
| `migrate-users` / `migrate-down-users` (root) | apply all users migrations / revert the last one |
| `seed` | load the sample users and shelves from `fixtures/users_fixture.json` (needs `migrate-users` in the root) |
| `run` | run the service locally |
| `docker-build` | build the `game-night/users:dev` image |
| `up` / `logs` | start PostgreSQL and the users container / follow its logs |
| `k8s-forward` / `k8s-logs` | forward `localhost:50052` to the service in the local cluster / follow its logs |
| `test` / `test-integration` | unit tests / integration tests (need Docker) |

The whole system on the local cluster is deployed from the repository root (`make k8s-up`, see below). The Make defaults match the root `docker-compose.yml`; override them like `make run USERS_GRPC_ADDR=:9000`.

### Running in containers

The service has a multi-stage [Dockerfile](Dockerfile) (build on `golang:1.26-alpine`, run on `distroless/static:nonroot`, non-root user) and a `migrate` stage with the SQL files, used by the Kubernetes Job. Build it from the **repository root**, because the service needs `proto/` (`make docker-build` does it). The container uses ~12 MiB of memory with the sample data and has a 64 MB limit in compose, like in Kubernetes.

### Sample data

`make seed` runs [`fixtures/seed users`](../../fixtures/seed) (a separate Go module), which loads `fixtures/users_fixture.json`: 18 users and 448 shelf items, on games of the sample catalog (`fixtures/games_fixture.json`, so `AddToShelf` accepts them once the catalog is seeded too). It includes edge cases to try: archived users (one with a shelf), a user with an empty shelf, one with 120 games (to show paging), usernames with capital letters, a display name with Polish letters, multi-line bios and notes, users without bio and country, and three demo accounts (`demo.collector`, `demo.newbie`, `demo.casual`).

- it is **idempotent**: users are upserted by id, and the shelf of every user in the fixture is **replaced as a whole**, so after the run the database matches the fixture. Manual changes to the shelves of these users are lost; users that are not in the fixture are left alone;
- it runs in a single transaction: if anything fails, nothing is written;
- it moves the `id` sequence past the largest fixture id, so `AddUser` keeps working (new users get ids above 15);
- it fails with a clear message if a username is already used by another id;
- the format of the fixture is strict (unknown fields are errors) and its own tests check it against the rules of this service and the games of the sample catalog.

It uses the same `USERS_DB_*` variables as the service.

## Kubernetes

Manifests are in [`deploy/k8s`](deploy/k8s) and built with kustomize (`kubectl apply -k`):

- `base/`: environment-independent description, the same as the catalog's: a `Deployment` (gRPC health probes, non-root, read-only root filesystem, dropped capabilities, memory limit), a `Service`, a one-off migration `Job` (image `users-migrate`, which contains `migrations/`) and the non-secret settings as a `ConfigMap`. Defaults are production-safe: `USERS_DB_SSLMODE=require`, gRPC reflection off.
- The local cluster is **one installation of the whole system**, in [`deploy/k8s/local`](../../deploy/k8s/local) in the repository root: the `board-game-picker` namespace, **one** PostgreSQL `StatefulSet` ([`deploy/postgres`](../../deploy/postgres), the init script creates a database and a role per service, like in compose), throw-away Secrets, the catalog and the users services. `users` reaches the catalog at `catalog:50051`. (The catalog can also run alone with its own overlay and PostgreSQL, see its README.)

### Local cluster

With Docker Desktop: *Settings → Kubernetes → Enable Kubernetes*. The cluster sees images built with the local Docker, so there is no registry. From the **repository root**:

```sh
make k8s-up        # builds the images of both services, deploys, waits for the migrations
make k8s-seed      # optional: load the sample games and users (through a temporary port-forward)
make -C services/users k8s-forward     # in another terminal: localhost:50052 -> the service (use grpcurl as above)
make -C services/users k8s-logs
make k8s-down      # removes everything, including the database data
```

`make k8s-up` can be run again: it re-runs the migration Jobs (no-ops when nothing changed) and rolls out new images. On the very first deploy you will see failed `*-migrate` pods and restarts of the service pods: PostgreSQL is still starting, the Jobs retry (`backoffLimit: 6`) and the services exit when they cannot ping the database, so Kubernetes starts them again until PostgreSQL is ready.

## Production notes

The same points as in the [catalog README](../catalog/README.md#production-notes) apply (plain Kubernetes, nothing k3s-specific; no production overlay in the repository, because it depends on the registry and the database you use). Create one that includes `../../base` and provides:

- **The `users-db` Secret** with the keys `username`, `password` (read as `USERS_DB_USER` and `USERS_DB_PASSWORD`) and `database-url` (`postgres://USER:PASSWORD@HOST:5432/users?sslmode=require`, used only by the migration Job; **the password in it must be URL-encoded**). Created by you, never committed.
- **The database settings** (`USERS_DB_HOST`, ...) through a `configMapGenerator` entry with `behavior: merge`, keeping `USERS_DB_SSLMODE=require`. Use an external or operator-managed PostgreSQL.
- **The catalog address** (`USERS_CATALOG_ADDR`, default `catalog:50051`, the Service in the same namespace).
- **The images** (`docker build -f services/users/Dockerfile -t REGISTRY/users:TAG .`, and `--target migrate` for the migration image), pushed to a registry the server can pull from, set with `images:`.

Also:

- **Migrations** run as the `users-migrate` Job. A Job cannot be changed once created, so delete it before deploying a new image (`kubectl -n <ns> delete job users-migrate --ignore-not-found`); `make k8s-up` does this locally. Do not seed production: `seed` is for sample data only.
- **Traffic to the catalog is not encrypted yet.** The catalog server does not serve TLS, so the manifests set `USERS_CATALOG_TLS=false`. The `users` client is ready for TLS (`USERS_CATALOG_TLS=true`, system root certificates); what is missing is TLS (better: mutual TLS with certificates from your own CA) on the servers, or a service mesh that does it. Until then keep the services on a private network.
- **Resilience of the catalog call** is described in "Dependency on the catalog". The retry and the circuit breaker work inside each replica; with several replicas each one has its own breaker. A mesh (for example Envoy/Istio) can take over the same job at the infrastructure level.
- **Memory.** About 12 MiB idle with the sample data. The Deployment requests 16 MiB and is limited to 64 MiB, with `GOMEMLIMIT=48MiB` (compose sets the same). There is no CPU limit on purpose. Measured with `loadtest/limits.sh` on 6 CPUs, `GetUser` with 500 shelf items, one run of 10 s from a fresh container per point: 25 MiB with 100 requests at once, 42 MiB with 500, 48-60 MiB flooded with 4 000 (over `USERS_MAX_IN_FLIGHT` rejected); nothing was killed. Raise the numbers if shelves or page sizes grow.
- **No archived-user cleanup:** `DeleteUser` only archives, so profiles and shelves are kept. Removing them for good (for example to honour a request to delete personal data) is not implemented.
- **Not included yet:** an Ingress or gateway, authorization of calls (the [`auth` service](../auth/README.md) issues the tokens, the gateway will check them), NetworkPolicies, autoscaling, a PodDisruptionBudget and TLS for gRPC.

## Project layout

```
services/users/
├── cmd/users/              # main: wiring, graceful shutdown
├── internal/
│   ├── config/             # USERS_* configuration and its validation
│   ├── catalogclient/      # client of the catalog: timeout, retry, circuit breaker, TLS switch
│   ├── domain/             # domain models
│   ├── service/            # business rules: validation, error mapping, game check
│   ├── repository/         # repository interface and filters
│   │   └── postgres/       # PostgreSQL implementation (pgx)
│   └── transport/rpc/      # gRPC server, mappers, interceptors
├── migrations/             # SQL migrations (golang-migrate format)
├── Dockerfile              # service image and `migrate` image (build context: repo root)
├── deploy/k8s/base/        # Kubernetes manifests (kustomize); the local overlay is in the repository root
└── Makefile
```

## Tests

```sh
make test               # unit tests
make test-integration   # integration tests, need Docker
```

The sample-data loader has its own tests (`cd ../../fixtures/seed && go test ./... && CGO_ENABLED=0 go test -tags integration ./...`).

Unit tests cover the service (against a hand-written fake repository and game checker), the catalog client (against an in-memory catalog server: answers, retries, timeout, breaker states and logs), the configuration, the gRPC server and the mappers, and the interceptors.

Integration tests (build tag `integration`, in `internal/repository/postgres`) start a real PostgreSQL 16 with [testcontainers](https://golang.testcontainers.org/), create the schema from `migrations/` and check, against known data: the migration (up, down, up), the user lifecycle (unique usernames, case-insensitivity, archiving), every `GetUsers` filter, sorting and paging, and the shelf (merge semantics, moving between sections and `added_at`, paging, and the snapshot read of a user with a shelf). `make test-integration` sets `CGO_ENABLED=0`, which testcontainers does not need and which avoids linker problems with some macOS SDKs.
