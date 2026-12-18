# Recommendgame service

gRPC service that answers four questions about board games: what to play tonight from my own shelf, what new game is worth trying, which games are like a given one, and which games are like the ones I rated high. It is **stateless**: no database, no cache server. It reads games from the [catalog](../catalog/README.md) and shelves from [users](../users/README.md), and is an independent Go module (`services/recommendgame/go.mod`).

It is a trusted internal service, like `users`: it takes `user_id` as a field of the request and does not check who is asking. Who may ask for whom is decided by the gateway, so the port must not be public.

## API

Defined in [`proto/recommendgame`](../../proto/recommendgame) (`recommendgame.RecommendGameService`):

| RPC | Description |
|---|---|
| `GetRandomGameForTonight` | one random game from the user's **owned** games that fits the conditions (number of players, time); every game has the same chance |
| `GetRecommendation` | up to 10 games the user does not have (neither owned nor on the wishlist), best rated first; `mechanics` and `categories` are preferences that order the games, not filters |
| `GetSimilarGames` | up to 10 base games like the given one, by the share of mechanics and categories they have in common (Jaccard index) |
| `GetBasedOnRatings` | up to 10 base games like the games the user rated `min_rating` or higher (default 7), not on the shelf; a game is as good as it is similar to the **closest** liked game |

Only base games (`type = boardgame`) are recommended. Equally good games are ordered by the catalog's bayes average, then by id, so an answer is always the same for the same data.

### Errors

Clients only get a fixed, safe message; the full cause is written to the server log.

| Code | When |
|---|---|
| `InvalidArgument` | a bad request, with every problem listed (`google.rpc.BadRequest`) |
| `NotFound` | no such user or game; for the random game also an empty pool (`ErrorInfo` reason `NO_OWNED_GAMES` or `NO_MATCHING_GAMES`) |
| `ResourceExhausted` | the service already serves `RECOMMEND_MAX_IN_FLIGHT` requests; nothing was read, try again in a moment |
| `FailedPrecondition` | `GetBasedOnRatings` with fewer than 3 liked games (`ErrorInfo` reason `NOT_ENOUGH_RATINGS`, with the number missing) |
| `Unavailable` | the catalog or users service cannot answer, try again later |
| `DeadlineExceeded` | the request did not fit in its time budget (`RECOMMEND_REQUEST_TIMEOUT`) |

There is no degraded mode: when a service the request needs is down, the answer is `Unavailable`, not a quietly worse result.

## How games are compared

`GetSimilarGames` and `GetBasedOnRatings` have to compare a game with every base game of the catalog (about 2000 in the sample data (9 900 before the sample catalog was made from real data)). Asking the catalog for all of them on every request cost about 100 ms and 15 MiB per request and kept the catalog busy, so the service keeps a compact copy instead:

- **The index** holds, for every base game, only its id, its bayes average and its mechanics and categories as bits (`internal/gameindex`, `internal/scoring`). It is read from the catalog page by page on the first request and again after `RECOMMEND_INDEX_TTL`; requests that arrive while it is being read wait for the same read. A change in the catalog shows in the answers after at most that time.
- **If reading the index fails** (the catalog is down) after the TTL, the request gets `Unavailable`. The old index is not used instead, because the answer would look fresh and not be. The next request tries again.
- **A request** compares the liked games with the index in memory, keeps the best 10 while it goes, and asks the catalog only for those 10 games.
- **At most `RECOMMEND_MAX_CONCURRENT_RANKING` requests compare games at the same time**; the others wait for their turn, no longer than their time budget. Only the comparing is limited, not the calls to the other services. This bounds the CPU and memory that ranking takes.

## Overload

The service serves at most `RECOMMEND_MAX_IN_FLIGHT` requests at the same time. Up to 8 of them compare games, the others wait for their turn; a request over the limit is rejected at once with `ResourceExhausted`, before it reads anything. The health check is not counted, so a busy service is not restarted as a dead one. Rejections are logged only at `debug` level, because there can be thousands a second. The caller decides whether to try again (with a pause, not at once).

`GetRecommendation` and `GetRandomGameForTonight` do not use the index: the catalog filters for them.

## Configuration

Environment variables (prefix `RECOMMEND_`):

| Variable | Default | Description |
|---|---|---|
| `RECOMMEND_CATALOG_ADDR` | **required** | address of the catalog (`host:port`) |
| `RECOMMEND_USERS_ADDR` | **required** | address of the users service |
| `RECOMMEND_CATALOG_TIMEOUT`, `RECOMMEND_USERS_TIMEOUT` | `2s` | one call to that service, retries included |
| `RECOMMEND_CATALOG_TLS`, `RECOMMEND_USERS_TLS` | `false` | TLS to that service (plaintext otherwise) |
| `RECOMMEND_*_BREAKER_MIN_REQUESTS` | `5` | the circuit breaker of that service opens when at least this many calls... |
| `RECOMMEND_*_BREAKER_FAILURE_RATIO` | `0.6` | ...in the window failed in at least this share (above 0, at most 1)... |
| `RECOMMEND_*_BREAKER_WINDOW` | `30s` | ...(the window)... |
| `RECOMMEND_*_BREAKER_OPEN_TIMEOUT` | `30s` | ...and it stays open for this long |
| `RECOMMEND_REQUEST_TIMEOUT` | `3s` | the budget of one whole request: the calls and the comparing have to fit in it |
| `RECOMMEND_INDEX_TTL` | `5m` | how long the index of the catalog is used before it is read again |
| `RECOMMEND_MAX_CONCURRENT_RANKING` | `8` | requests that compare games at the same time (at least 1) |
| `RECOMMEND_MAX_IN_FLIGHT` | `100` | requests served at the same time; further ones are rejected at once (at least 1) |
| `RECOMMEND_GRPC_ADDR` | `:50053` | address to listen on |
| `RECOMMEND_GRPC_REFLECTION` | `false` | `true` enables gRPC server reflection (used by `grpcurl` without a `.proto`) |
| `RECOMMEND_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |

The service starts without the catalog and users (the connections are lazy) and answers `Unavailable` until they are up. A value that makes no sense (a zero timeout, a breaker that never trips) stops the start with an error that names the variable.

Logs are JSON lines on stderr (one line per gRPC call: method, code, duration, and the full error if any).

## Local development

Start the whole system from the repository root, which builds and starts the catalog, users and recommendgame containers (reflection is on locally):

```sh
make start
grpcurl -plaintext localhost:50053 list
grpcurl -plaintext -d '{"user_id": 13}' localhost:50053 recommendgame.RecommendGameService/GetBasedOnRatings
grpcurl -plaintext -d '{"game_id": 7777}' localhost:50053 recommendgame.RecommendGameService/GetSimilarGames
grpcurl -plaintext -d '{"user_id": 13, "players_count": 4}' localhost:50053 recommendgame.RecommendGameService/GetRandomGameForTonight
make stop
```

Make targets (`make -C services/recommendgame <target>`, or `make help` there): `run` (the service from source against the running catalog and users), `docker-build`, `up`, `logs`, `test`, `test-integration`, `k8s-forward`, `k8s-logs`.

## Kubernetes

Manifests are in [`deploy/k8s/base`](deploy/k8s/base) (kustomize): a `Deployment` (gRPC health probes, non-root, read-only root filesystem, dropped capabilities, memory limit), a `Service` and the non-secret settings as a `ConfigMap`. There is no database, so no migration Job and no Secret. Defaults are production-safe: gRPC reflection off.

`make k8s-up` in the repository root deploys the whole system to a local cluster (see the [users README](../users/README.md#kubernetes)); `make k8s-forward` here forwards `localhost:50053` to it.

**Image tags.** The cluster node keeps its own copy of images and does not fetch a newer one under a name it already has, so `make k8s-up` tags every built image by its content ([`apply-with-content-tags.sh`](../../deploy/k8s/apply-with-content-tags.sh)).

## Production notes

- **The port must not be public.** The service trusts the caller about `user_id`. Only the gateway is reachable from outside.
- **Memory and CPU.** Measured with `make loadtest-recommendgame` on `GetBasedOnRatings` of user 13, the heaviest case in the sample data (22 liked games, about 9 900 base games: the earlier sample catalog; it has 2000 games with real attributes now and the shelf of user 13 was redone, so these numbers have not been measured again), in containers on a machine with 6 CPUs and 12 GB given to Docker, with the catalog and users running next to it. The Deployment requests 32 MiB and is limited to 64 MiB, with `GOMEMLIMIT=48MiB` (compose sets the same); there is no CPU limit on purpose (a limit only causes throttling). Idle it uses about 9 MiB.

  Within the limit of requests in flight (measured before that limit was added):

  | Requests at once | Requests/s | p50 | p95 | peak memory |
  |---|---|---|---|---|
  | 1 | 320 | 3 ms | 3 ms | 26 MiB |
  | 20 | 1 570 | 12 ms | 18 ms | 30 MiB |
  | 100 | 1 710 | 57 ms | 89 ms | 40 MiB |

  Flooded with 500 requests at once by a client that retries immediately (16 000-20 000 calls a second, almost all rejected), three fresh containers for each limit, each starting with reading the index:

  | `RECOMMEND_MAX_IN_FLIGHT` | peak memory of the three runs | answered calls, p95 |
  |---|---|---|
  | 200 | 41, 63, 63 MiB | 250-265 ms |
  | 100 | 56, 59, 56 MiB | 160-175 ms |

  The default is 100 for that margin. Nothing was killed, but **the margin under 64 MiB is thin** and the limit of requests in flight does not bound memory as tightly as one might expect: the server still receives and decodes every rejected call. The real protection against a flood is a rate limit in front of the service (gateway, not built yet). Memory is sampled about once a second, so a short peak can be higher. The index grows with the catalog, so measure again if the catalog grows.
- **Before the index** (the first version, every request read the games from the catalog) the same test gave about 16 requests/s at 5 or 20 requests at once, 1.3 s p50 at 20, 346 MiB of memory at 20, and with a 64 MiB limit the container was killed for lack of memory at 5.
- **The size of the semaphore** (`RECOMMEND_MAX_CONCURRENT_RANKING=8`) did not lower the throughput in the same test (1 550 requests/s with 8 places, 1 580 with 1 000, at 100 requests at once) and kept memory a little lower (41 MiB against 49 MiB; measured with a 128 MiB limit). Measure again on your hardware before changing it.
- **The catalog** (limit 64 MiB) reached about 51 MiB during these tests and was not killed. That is a thin margin: raise its limit if its data or load grows.
- **gRPC reflection stays off** (`RECOMMEND_GRPC_REFLECTION=false`, the default).
- **Probes** are native gRPC probes on the standard health service (Kubernetes 1.24+), which k3s supports.
- **Not included yet:** an Ingress or gateway in front of the service, NetworkPolicies, autoscaling, a PodDisruptionBudget and TLS for gRPC.

## Project layout

```
services/recommendgame/
├── cmd/recommendgame/      # main: config, wiring, graceful shutdown
├── internal/
│   ├── config/             # RECOMMEND_* variables and their validation
│   ├── domain/             # domain models and errors
│   ├── catalogclient/      # client of the catalog (timeout, retry, circuit breaker)
│   ├── usersclient/        # client of the users service
│   ├── resilience/         # retry and circuit breaker shared by the clients
│   ├── gameindex/          # compact copy of the base games, refreshed after a TTL
│   ├── scoring/            # pure functions: preferences, Jaccard similarity on bits
│   ├── limiter/            # bounds how many requests compare games at once
│   ├── service/            # the four operations, validation, error mapping
│   └── transport/rpc/      # gRPC server, mappers, interceptors
├── Dockerfile              # service image (build context: repo root)
├── deploy/k8s/base/        # Kubernetes manifests (kustomize)
└── Makefile
```

## Tests

```sh
make -C services/recommendgame test              # unit tests with the race detector
make start                                       # in the repository root: real catalog and users
make -C services/recommendgame test-integration  # the four RPCs against them (build tag `integration`)
make loadtest-recommendgame                      # in the repository root: load and memory measurement
```

The unit tests need no Docker. The integration tests need the running catalog and users with the sample data (addresses from `RECOMMEND_IT_CATALOG_ADDR` and `RECOMMEND_IT_USERS_ADDR`, default `localhost:50051` and `localhost:50052`) and fail with the error of the first call when they are not there. `scoring` checks the bit version of the comparison against the first, slow version on random data.
