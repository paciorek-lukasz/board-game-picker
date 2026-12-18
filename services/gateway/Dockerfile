# Build from the repository root (the service needs ./proto):
#   docker build -f services/gateway/Dockerfile -t game-night/gateway .

FROM golang:1.26-alpine AS build
WORKDIR /src

# Dependencies first, so this layer is cached until a go.mod/go.sum changes.
# services/gateway/go.mod has `replace .../proto => ../../proto`, hence the same layout here.
COPY proto/go.mod proto/go.sum ./proto/
COPY services/gateway/go.mod services/gateway/go.sum ./services/gateway/
RUN cd services/gateway && go mod download

COPY proto ./proto
COPY services/gateway ./services/gateway

WORKDIR /src/services/gateway
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gateway ./cmd/gateway


FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/gateway /gateway

EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/gateway"]
