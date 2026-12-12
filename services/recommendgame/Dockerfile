# Build from the repository root (the service needs ./proto):
#   docker build -f services/recommendgame/Dockerfile -t game-night/recommendgame .

FROM golang:1.26-alpine AS build
WORKDIR /src

# Dependencies first, so this layer is cached until a go.mod/go.sum changes.
# services/recommendgame/go.mod has `replace .../proto => ../../proto`, hence the same layout here.
COPY proto/go.mod proto/go.sum ./proto/
COPY services/recommendgame/go.mod services/recommendgame/go.sum ./services/recommendgame/
RUN cd services/recommendgame && go mod download

COPY proto ./proto
COPY services/recommendgame ./services/recommendgame

WORKDIR /src/services/recommendgame
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/recommendgame ./cmd/recommendgame


# No database, so no migrations image: the service is stateless (ADR 0002).
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/recommendgame /recommendgame

EXPOSE 50053
USER nonroot:nonroot
ENTRYPOINT ["/recommendgame"]
