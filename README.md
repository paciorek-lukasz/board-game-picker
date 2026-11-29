# Board Game Picker

Microservices backend in Go (gRPC, PostgreSQL) for planning a board game night: a game catalog, user shelves and a "what should we play tonight" recommender. Backend only, no frontend.

The target architecture is described in [PLAN.md](PLAN.md).

## Services

Each service is an independent Go module with its own database and its own Dockerfile.

| Service | Status | Docs |
|---|---|---|
| `catalog` | implemented: gRPC CRUD and filtering on PostgreSQL | [services/catalog](services/catalog/README.md) |
| `users` | planned | |
| `recommendgame` | planned | |
| `gateway` | planned | |

## Repository layout

```
.
├── go.work                 # Go workspace tying the modules together
├── proto/                  # .proto files and generated Go code (own module)
├── services/
│   └── catalog/            # catalog service (own module, Makefile)
├── deploy/postgres/init/   # creates one database and role per service in the shared local PostgreSQL
├── fixtures/               # sample data (games, users) and the `seed` loader (own module)
├── docker-compose.yml      # local PostgreSQL (one instance, a database per service), services, migrate tools
└── Makefile                # protobuf code generation, local PostgreSQL and migrations
```

## Getting started

```sh
make db-up migrate        # shared local PostgreSQL (a database per service) and the schemas
make -C services/catalog seed run
```

`make help` lists the root targets (`db-up`, `db-down`, `db-reset`, `createdb`, `migrate`, ...).

Details (configuration, `grpcurl` examples, Make targets): [services/catalog/README.md](services/catalog/README.md#local-development). Kubernetes manifests (kustomize) and production notes: [services/catalog/README.md](services/catalog/README.md#kubernetes).

## Protobuf

Generated code is committed. To regenerate after changing a `.proto` file:

```sh
make install-deps   # installs protoc-gen-go and protoc-gen-go-grpc (needs protoc)
make generate
```
