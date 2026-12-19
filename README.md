# Board Game Picker

Microservices backend in Go (gRPC, PostgreSQL) for planning a board game night: a game catalog, user shelves, a "what should we play tonight" recommender and accounts with tokens, behind an HTTP/JSON gateway. A web page (`web/`, React and TypeScript) sits in front of it: catalog with filters, shelf, recommendations, a game for tonight, profiles and an admin panel.

## Services

Each service is an independent Go module with its own database and its own Dockerfile.

| Service | Status | Docs |
|---|---|---|
| `catalog` | implemented: gRPC CRUD and filtering on PostgreSQL | [services/catalog](services/catalog/README.md) |
| `users` | implemented: user profiles and shelves (owned / wishlist) over gRPC; checks games in the catalog | [services/users](services/users/README.md) |
| `recommendgame` | implemented: four recommendation RPCs (random game for tonight, recommendation, similar games, based on ratings); stateless, reads the catalog and users | [services/recommendgame](services/recommendgame/README.md) |
| `auth` | implemented: registration, sign-in, rotating refresh tokens and roles; demo accounts | [services/auth](services/auth/README.md) |
| `web` | implemented: the page (React and TypeScript), served by nginx together with the API | [web](web/README.md) |
| `gateway` | implemented: the public HTTP/JSON API (sign-in with a refresh token cookie, games, profile, shelf, recommendations, admin), rate limits | [services/gateway](services/gateway/README.md) |

## Repository layout

```
.
├── go.work                 # Go workspace tying the modules together
├── proto/                  # .proto files and generated Go code (own module)
├── services/
│   ├── catalog/            # catalog service (own module, Makefile)
│   ├── users/              # users service (own module, Makefile)
│   ├── recommendgame/      # recommendgame service (own module, Makefile)
│   ├── auth/               # auth service (own module, Makefile)
│   └── gateway/            # gateway: the public HTTP API (own module, Makefile)
├── web/                    # the page: React, TypeScript, Vite, Tailwind; nginx image, Playwright tests (own Node project)
├── deploy/
│   ├── postgres/           # init script (one database and role per service) and the local PostgreSQL for Kubernetes
│   └── k8s/local/          # the whole system on a local Kubernetes cluster (kustomize)
├── fixtures/               # sample data (games, users), the `seed` loader and the `build` tool that makes the games from real data (own modules)
├── docker-compose.yml      # local PostgreSQL (one instance, a database per service), services, migrate tools
└── Makefile                # make start/stop, protobuf code generation, local PostgreSQL, migrations, local Kubernetes
```

## Getting started

### Requirements

| Tool | For | Needed |
|---|---|---|
| Go (see `go.work`) | `make seed` (the loader runs with `go run`), running services without Docker, tests | always |
| Docker with Compose v2 | PostgreSQL, the services as containers, migrations | always |
| `make` | every command below | always |
| [`grpcurl`](https://github.com/fullstorydev/grpcurl) (`brew install grpcurl`) | trying the API | optional |
| `protoc` (`make install-deps` adds the Go plugins) | only after changing a `.proto` file | optional |
| `kubectl` and a local cluster (Docker Desktop: Settings > Kubernetes) | the Kubernetes variant | optional |

### One command

```sh
make start    # PostgreSQL + migrations + sample data + catalog (:50051) + users (:50052) + recommendgame (:50053) + auth (:50054) + gateway (HTTP, :8080) + the page (:8081)
make stop     # stops it all; the data is kept (make db-reset deletes it)
make status   # container states
```

`make start` is safe to repeat: it starts PostgreSQL (one instance, a database per service), applies the migrations, loads the sample games and users (idempotent), then builds and starts the service containers, waits until they are healthy and creates the demo accounts (their passwords are in `.local/seed.env`, see the [auth README](services/auth/README.md#demo-accounts)). The services listen with gRPC reflection on, so `grpcurl` needs no `.proto` files.

Check that it works:

```sh
curl -s localhost:8080/v1/game-attributes | head -c 200                 # through the gateway (HTTP)
grpcurl -plaintext localhost:50052 grpc.health.v1.Health/Check          # {"status": "SERVING"}
grpcurl -plaintext -d '{"limit":3,"sort_by":"USER_SORT_BY_USERNAME"}' localhost:50052 users.UsersService/GetUsers
grpcurl -plaintext -d '{"username":"bigshelf.gamer","include_shelf":true,"shelf_limit":3}' localhost:50052 users.UsersService/GetUser
grpcurl -plaintext -d '{"limit":3}' localhost:50051 catalog.CatalogService/GetGames
```

More calls (adding users, shelves, errors): [users README](services/users/README.md#trying-it). The HTTP API (sign-in, shelf, recommendations): [gateway README](services/gateway/README.md#api). The gRPC ports are published on `127.0.0.1` only: the services trust their callers, so on a server only the gateway may be reachable from the network.

### Step by step and running from source

Run the services with `go run` (handy for debugging) instead of containers:

```sh
make db-up migrate seed              # shared local PostgreSQL (a database per service), the schemas, sample data
make -C services/catalog run         # the catalog on :50051 (in its own terminal)
make -C services/users run           # the users service on :50052 (in another terminal; AddToShelf asks the catalog)
```

`make help` lists the root targets (`start`, `stop`, `db-up`, `db-down`, `db-reset`, `createdb`, `migrate`, `seed`, ...). Without the catalog the users service still starts, and only `AddToShelf` answers `Unavailable`.

Details (configuration, `grpcurl` examples, Make targets): [catalog](services/catalog/README.md#local-development) and [users](services/users/README.md#local-development). Production notes: [catalog](services/catalog/README.md#production-notes) and [users](services/users/README.md#production-notes).

### Kubernetes

The whole system (one PostgreSQL with a database per service and all the services) runs on a local cluster such as Docker Desktop's Kubernetes:

```sh
make k8s-up        # builds the images, deploys, waits for the migrations
make k8s-seed      # sample games and users
make -C services/users k8s-forward     # localhost:50052 -> users
make -C services/gateway k8s-forward   # localhost:8080 -> gateway (HTTP)
kubectl -n board-game-picker port-forward svc/catalog 50051:50051   # localhost:50051 -> catalog
make k8s-down      # removes everything, including the data
```

The manifests are kustomize bases in each service (`services/<name>/deploy/k8s/base`) composed by [`deploy/k8s/local`](deploy/k8s/local). Details: [users README](services/users/README.md#kubernetes). The catalog can still run alone with its own overlay and PostgreSQL ([catalog README](services/catalog/README.md#kubernetes)).

## Protobuf

Generated code is committed. To regenerate after changing a `.proto` file:

```sh
make install-deps   # installs protoc-gen-go and protoc-gen-go-grpc (needs protoc)
make generate
```
