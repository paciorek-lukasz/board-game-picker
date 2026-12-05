# Board Game Picker

Microservices backend in Go (gRPC, PostgreSQL) for planning a board game night: a game catalog, user shelves and a "what should we play tonight" recommender. Backend only, no frontend.

The target architecture is described in [PLAN.md](PLAN.md).

## Services

Each service is an independent Go module with its own database and its own Dockerfile.

| Service | Status | Docs |
|---|---|---|
| `catalog` | implemented: gRPC CRUD and filtering on PostgreSQL | [services/catalog](services/catalog/README.md) |
| `users` | implemented: user profiles and shelves (owned / wishlist) over gRPC; checks games in the catalog | [services/users](services/users/README.md) |
| `recommendgame` | planned | |
| `gateway` | planned | |

## Repository layout

```
.
├── go.work                 # Go workspace tying the modules together
├── proto/                  # .proto files and generated Go code (own module)
├── services/
│   ├── catalog/            # catalog service (own module, Makefile)
│   └── users/              # users service (own module, Makefile)
├── deploy/
│   ├── postgres/           # init script (one database and role per service) and the local PostgreSQL for Kubernetes
│   └── k8s/local/          # the whole system on a local Kubernetes cluster (kustomize)
├── fixtures/               # sample data (games, users) and the `seed` loader (own module)
├── docker-compose.yml      # local PostgreSQL (one instance, a database per service), services, migrate tools
└── Makefile                # protobuf code generation, local PostgreSQL, migrations, local Kubernetes
```

## Getting started

```sh
make db-up migrate        # shared local PostgreSQL (a database per service) and the schemas
make -C services/catalog seed run    # the catalog on :50051 (in its own terminal)
make -C services/users seed run      # the users service on :50052 (in another terminal; AddToShelf asks the catalog)
```

`make help` lists the root targets (`db-up`, `db-down`, `db-reset`, `createdb`, `migrate`, ...).

Details (configuration, `grpcurl` examples, Make targets): [catalog](services/catalog/README.md#local-development) and [users](services/users/README.md#local-development). Production notes: [catalog](services/catalog/README.md#production-notes) and [users](services/users/README.md#production-notes).

### Kubernetes

The whole system (one PostgreSQL with a database per service, catalog and users) runs on a local cluster such as Docker Desktop's Kubernetes:

```sh
make k8s-up        # builds the images, deploys, waits for the migrations
make k8s-seed      # sample games and users
make -C services/users k8s-forward     # localhost:50052 -> users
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
