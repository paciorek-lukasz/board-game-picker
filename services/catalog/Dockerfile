# Build from the repository root (the service needs ./proto):
#   docker build -f services/catalog/Dockerfile -t catalog .

FROM golang:1.25-alpine AS build
WORKDIR /src

# Dependencies first, so this layer is cached until a go.mod/go.sum changes.
# services/catalog/go.mod has `replace .../proto => ../../proto`, hence the same layout here.
COPY proto/go.mod proto/go.sum ./proto/
COPY services/catalog/go.mod services/catalog/go.sum ./services/catalog/
RUN cd services/catalog && go mod download

COPY proto ./proto
COPY services/catalog ./services/catalog

WORKDIR /src/services/catalog
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/catalog ./cmd/catalog


FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/catalog /catalog

EXPOSE 50051
USER nonroot:nonroot
ENTRYPOINT ["/catalog"]
