# Build from the repository root (the service needs ./proto):
#   docker build -f services/users/Dockerfile -t game-night/users .

FROM golang:1.26-alpine AS build
WORKDIR /src

# Dependencies first, so this layer is cached until a go.mod/go.sum changes.
# services/users/go.mod has `replace .../proto => ../../proto`, hence the same layout here.
COPY proto/go.mod proto/go.sum ./proto/
COPY services/users/go.mod services/users/go.sum ./services/users/
RUN cd services/users && go mod download

COPY proto ./proto
COPY services/users ./services/users

WORKDIR /src/services/users
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/users ./cmd/users


# Migrations image (build with --target migrate): the SQL files plus the migrate tool,
# used by the Kubernetes Job. Placed before the final stage so that a plain
# `docker build` still produces the service image.
FROM migrate/migrate:v4.18.1 AS migrate
COPY services/users/migrations /migrations


FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/users /users

EXPOSE 50052
USER nonroot:nonroot
ENTRYPOINT ["/users"]
