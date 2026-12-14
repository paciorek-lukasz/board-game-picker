# Build from the repository root (the service needs ./proto):
#   docker build -f services/auth/Dockerfile -t game-night/auth .

FROM golang:1.26-alpine AS build
WORKDIR /src

# Dependencies first, so this layer is cached until a go.mod/go.sum changes.
# services/auth/go.mod has `replace .../proto => ../../proto`, hence the same layout here.
COPY proto/go.mod proto/go.sum ./proto/
COPY services/auth/go.mod services/auth/go.sum ./services/auth/
RUN cd services/auth && go mod download

COPY proto ./proto
COPY services/auth ./services/auth

WORKDIR /src/services/auth
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/auth ./cmd/auth


# Migrations image (build with --target migrate): the SQL files plus the migrate tool,
# used by the Kubernetes Job. Placed before the final stage so that a plain
# `docker build` still produces the service image.
FROM migrate/migrate:v4.18.1 AS migrate
COPY services/auth/migrations /migrations


FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/auth /auth

EXPOSE 50054
USER nonroot:nonroot
ENTRYPOINT ["/auth"]
