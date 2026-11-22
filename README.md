# Board Game Picker

Microservices backend in Go (gRPC, PostgreSQL) for planning a board game night: a game catalog, user shelves and a "what should we play tonight" recommender. Backend only, no frontend.

The target architecture is described in [PLAN.md](PLAN.md).

## Services

Each service is an independent Go module with its own database and (soon) its own Dockerfile.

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
│   └── catalog/            # catalog service (own module, Makefile, docker-compose)
├── fixtures/               # sample data (games, users)
└── Makefile                # protobuf code generation
```

## Getting started

Run the catalog service locally: see [services/catalog/README.md](services/catalog/README.md#local-development).

## Protobuf

Generated code is committed. To regenerate after changing a `.proto` file:

```sh
make install-deps   # installs protoc-gen-go and protoc-gen-go-grpc (needs protoc)
make generate
```
