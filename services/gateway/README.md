# Gateway

The only public entry to the system: HTTP and JSON on `:8080`. It checks who is asking and what they
may do, limits how much a client may send, and calls the other services over gRPC. Those services
(`catalog`, `users`, `recommendgame`, `auth`) trust whoever calls them, so **their ports must never be
reachable from the network**. Design and the reasons for it: `docs/adr/0004-gateway-design.md`.

## API

JSON in `snake_case`. A request with a body needs `Content-Type: application/json`, at most 16 KiB, one
object, and no field the gateway does not know (a misspelled field is a `400`, not silently ignored).
A query with a parameter the route does not know is a `400` too. Every answer has
`Cache-Control: no-store` and an `X-Request-Id`.

| Access | Route | What it does |
|---|---|---|
| open | `POST /v1/auth/register`, `/login` | create an account / sign in: `201`/`200` with `user_id`, `access_token`, `access_token_expires_at`; the refresh token goes only to the cookie |
| open | `POST /v1/auth/refresh`, `/logout` | new access token from the cookie / end the session (`204`) |
| open | `GET /v1/games`, `/v1/games/{id}`, `/v1/games/{id}/similar`, `/v1/game-attributes` | browse the catalog (filters and sorting as in the catalog, see below) |
| open | `GET /healthz`, `/readyz` | the gateway itself; not counted in any limit |
| signed in | `GET`, `PATCH /v1/me` | own profile; `PATCH` changes `display_name`, `bio`, `country` only |
| signed in | `GET /v1/me/shelf?section=owned\|wishlist&limit&offset` | the shelf with the data of each game (page of 50, at most 100) |
| signed in | `PUT`, `DELETE /v1/me/shelf/{game_id}` | put a game on the shelf `{section, rating?, notes?}` / take it off (`204`, `404` if it was not there) |
| signed in | `GET /v1/me/recommendations` | games to try next (`players_count`, `playing_time_max`, `min_age`, `min_bayes_average`, `mechanics`, `categories`) |
| signed in | `GET /v1/me/recommendations/based-on-ratings` | games like the ones you rated high (`min_rating`) |
| signed in | `GET /v1/me/tonight` | a random game from your shelf (`players_count`, `playing_time_max`) |
| signed in | `GET /v1/users/{username}` | the public profile of another user (an archived account is `404`) |
| admin | `GET /v1/admin/users` | list accounts (filters, sorting, page of 50, at most 100) |
| admin | `PUT /v1/admin/users/{id}/role` | `{"role": "user"\|"admin"}` |
| admin | `PATCH /v1/admin/users/{id}` | `{"is_active": false\|true}`: archive or restore |

An admin cannot change their own role or archive themselves (`409`, reason `CANNOT_CHANGE_OWN_ACCOUNT`).
`GET /v1/games` takes `name_contains`, `min_players`, `max_players`, `playing_time_max`, `min_age`,
`mechanics` (repeat it; all must match), `categories` (any), `min_bayes_average`,
`sort_by` (`rank`, `bayes_average`, `average`, `users_rated`, `year_published`, `name`, `playing_time`),
`sort_order` (`asc`, `desc`), `limit`, `offset`.

### Tokens, for a client

- Send the access token as `Authorization: Bearer <token>`. It is valid for 15 minutes.
- The refresh token lives in the cookie `refresh_token` (`HttpOnly`, `SameSite=Strict`, `Secure`,
  `Path=/v1/auth`): JavaScript cannot read it and the browser sends it only to `/v1/auth/*`.
  The frontend must be served from the same site as the API.
- **Refresh only when an answer says `reason: TOKEN_EXPIRED`.** Any other `401` (wrong password, no
  cookie, `INVALID_TOKEN`) means signing in again; refreshing after every `401` would loop on a wrong password.
- **Send at most one `refresh` at a time**, also across tabs: a used refresh token ends the whole session.
- A role change or the archiving of an account takes effect in the access tokens issued from then on, so up
  to 15 minutes later.

### Errors

Errors are `application/problem+json` (RFC 9457): `title`, `status`, `detail`, and where it applies `errors`
(`[{field, message}]`, all wrong fields at once) and `reason` (for programs). What a service says about a
mistake of the client (`4xx`) is passed on; what it says about its own failure (`5xx`) is only logged.

| Status | When |
|---|---|
| `400` | invalid fields, an unknown field or parameter, a body that is not an object, invalid UTF-8 |
| `401` | no, invalid or expired token (`reason`: `INVALID_TOKEN`, `TOKEN_EXPIRED`), a wrong password |
| `403` | not an admin; an archived account tried to sign in |
| `404`, `405` | not found (also an unknown route); a method the route does not have (`Allow` lists the right ones). A `reason` such as `NO_OWNED_GAMES` or `NO_MATCHING_GAMES` says why nothing was found |
| `409` | a conflict or a refusal, with a `reason` such as `NOT_ENOUGH_RATINGS` or `CANNOT_CHANGE_OWN_ACCOUNT` |
| `413`, `415` | body over 16 KiB, a `Content-Type` other than JSON |
| `429` | too many requests from you (`reason: RATE_LIMITED`) or a service is busy; `Retry-After` says when to come back |
| `499` | the client left before the answer (only in the log; nobody reads it) |
| `500` | a failure of the gateway or of a service that is not one of the above; the cause is only logged |
| `502` | a service answered something the gateway cannot use (for example the catalog refusing the games of a shelf, or `auth` answering without tokens) |
| `503`, `504` | a service is down, its circuit breaker is open, or the gateway is full; a call or a request ran out of time |

## Limits

- **Per address**, as a bucket of tokens (a new client may send the whole limit at once, then one request per
  refill): sign-ins and registrations `10`/min, everything else `120`/min (health checks have none).
  IPv6 clients are counted by their `/64` network.
- **Per account** (a valid token, from any address): `600`/min.
- Counters are in memory and idle ones are forgotten after 10 minutes; at most 10 000 keys per counter, and a
  new key over that gets `429`. This is why there is **one replica**: with more, every replica would count on its own.
- **Requests in flight:** `GATEWAY_MAX_IN_FLIGHT` (100); more get `503` at once. Every request in flight holds its answer in memory, so this is what keeps the gateway in 64 MiB.
- A client behind a shared address (a NAT) shares one limit. The demo accounts are shared too, so there is no
  limit by username (it would let anybody lock them out).
- The address of a client behind a proxy is read from `X-Forwarded-For` **only** for connections from the
  networks in `GATEWAY_TRUSTED_PROXIES` (the last address that is not a trusted proxy). Empty by default:
  nobody is believed. Whether an ingress passes the real address of the client has not been checked yet.

## Calls to the services

One connection per service, each with its own circuit breaker. A call has `GATEWAY_CALL_TIMEOUT` (4 s,
retries included) and a whole request has `GATEWAY_REQUEST_TIMEOUT` (8 s). A **read** that meets a busy service
(`ResourceExhausted`) is repeated, at most three attempts 100 ms apart; writes never are. A request that ran out
of time, or whose client left, does not count against a service.

## Configuration

| Variable | Default | Meaning |
|---|---|---|
| `GATEWAY_CATALOG_ADDR`, `GATEWAY_USERS_ADDR`, `GATEWAY_RECOMMENDGAME_ADDR`, `GATEWAY_AUTH_ADDR` | required | `host:port` of the gRPC services |
| `GATEWAY_JWT_PUBLIC_KEY` | required | Ed25519 public key (PEM, PKIX) that checks the access tokens; not a secret |
| `GATEWAY_COOKIE_SECURE` | `true` | `false` only for plain HTTP, where a `Secure` cookie is not kept |
| `GATEWAY_HTTP_ADDR` | `:8080` | address to listen on |
| `GATEWAY_MAX_IN_FLIGHT` | `100` | requests served at once |
| `GATEWAY_CALL_TIMEOUT`, `GATEWAY_REQUEST_TIMEOUT` | `4s`, `8s` | the call may not be longer than the request |
| `GATEWAY_BREAKER_{MIN_REQUESTS,FAILURE_RATIO,WINDOW,OPEN_TIMEOUT}` | `5`, `0.6`, `30s`, `30s` | circuit breaker of each service |
| `GATEWAY_LOGIN_RATE_PER_MINUTE`, `GATEWAY_REQUEST_RATE_PER_MINUTE`, `GATEWAY_ACCOUNT_RATE_PER_MINUTE` | `10`, `120`, `600` | the limits above |
| `GATEWAY_RATE_LIMIT_MAX_KEYS` | `10000` | addresses (and accounts) remembered, per counter |
| `GATEWAY_TRUSTED_PROXIES` | empty | networks (CIDR, comma separated) of the proxies in front of the gateway |
| `GATEWAY_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |

One JSON line per request: method, path (no query), status, duration, `request_id`, and `user_id` and `role` for a
valid token. Passwords, tokens and cookies are never logged. Health checks and requests refused by a limit are
logged at `debug` only.

## Local development

`make start` in the repository root runs everything, the gateway included, on `http://localhost:8080` (the cookie
is not `Secure` there). It derives the public key of the tokens from the key of `auth` into `.local/`.

```sh
. .local/seed.env      # the demo password, AUTH_SEED_DEMO_PASSWORD
curl -s "localhost:8080/v1/games?limit=2"
curl -s -c cookies.txt -H 'Content-Type: application/json' \
  -d "{\"username\":\"demo.collector\",\"password\":\"$AUTH_SEED_DEMO_PASSWORD\"}" localhost:8080/v1/auth/login
curl -s -H "Authorization: Bearer <access_token from the answer>" "localhost:8080/v1/me/shelf?limit=3"
curl -s -b cookies.txt -c cookies.txt -X POST localhost:8080/v1/auth/refresh
```

`make stop` in the repository root stops the gateway with everything else. The container needs `.local/gateway.env`
(`make start` creates it); without it the gateway refuses to start with `required key JWT_PUBLIC_KEY missing value`
and Docker keeps restarting it. `make help` in this directory lists the targets (`run`, `test`, `up`, `logs`, `k8s-forward`, ...).

## Kubernetes

The base in `deploy/k8s/base` is a Deployment (one replica, probes on `/healthz` and `/readyz`, which do not ask
the other services), a Service on `8080` and the ConfigMap `gateway-config`. It needs the ConfigMap
`gateway-jwt` with the key `public-key` (the PEM file); locally `make k8s-up` creates it. Without it the pod stays in
`CreateContainerConfigError` ("configmap gateway-jwt not found"). The Deployment may have two replicas for a moment
during a rollout (the rate counters of the old one are lost, as they are on any restart). **There is no Ingress
and no TLS here:** they belong to the deployment. When one is added, set `GATEWAY_TRUSTED_PROXIES` to the network
of the ingress and keep `GATEWAY_COOKIE_SECURE=true`.

```sh
make k8s-up                       # in the repository root
make -C services/gateway k8s-forward    # http://localhost:8080
```

A new key in `gateway-jwt` does not restart the Deployment: `kubectl rollout restart deployment/gateway`.

## Memory

The container is limited to 64 MiB with `GOMEMLIMIT=48MiB`. Idle in Docker Compose it uses about 10 MiB.
Measured with `make loadtest-gateway` (Docker with 6 CPUs, ApacheBench on the same machine, runs of 10 s, the
sample catalog of 2000 games; `MAX_IN_FLIGHT=100 SCENARIOS=shelf LEVELS=400 make loadtest-gateway` repeats a point):

| Load | Peak memory of the gateway |
|---|---|
| up to 100 requests at once (`browse`, `shelf`, `recommendations`) | 13-38 MiB, no errors |
| a flood of 400 connections to `shelf` with `GATEWAY_MAX_IN_FLIGHT=200` | 55-60 MiB (4 runs) |
| the same flood with **100** (the default) | 47-56 MiB (5 runs) |
| the same flood with 50 | 41-43 MiB (4 runs) |

Every request in flight holds its answer in memory (a shelf of 20 games with their expansions is tens of KB), so
the limit of requests in flight is what keeps the gateway in its limit. 100 was chosen: it leaves at least 8 MiB of room
in the worst run and serves about 1 400-1 450 good answers a second during the flood, against 1 650-1 750 with 200
(and 1 100-1 170 with 50). One run of a point varies by several MiB, so read the table as ranges. The flood is
answered with `503` at once, about 35 000 times a second. At 100 requests at once the gateway served
about 1 500 `browse`, 3 000 `shelf` and 640 `recommendations` a second.

The services behind it are the tighter ones: on the recommendation route `catalog` and `recommendgame` each
reached 57-62 MiB of their 64 MiB (a recommendation reads 500 whole games, with their expansions), with no
out-of-memory kill. Nothing was measured on Kubernetes.

## Project layout

```
services/gateway/
├── cmd/gateway/                    # main: wiring, server limits, graceful shutdown
├── internal/
│   ├── config/                     # GATEWAY_* configuration and its validation
│   ├── limiter/                    # places for requests in flight
│   ├── upstream/                   # connection to a service: timeout, retries of reads, circuit breaker
│   └── transport/httpapi/          # routes, errors, guard (tokens, roles), rate limits, logging
├── deploy/k8s/base/                # Kubernetes manifests (kustomize)
├── Dockerfile
└── Makefile
```
