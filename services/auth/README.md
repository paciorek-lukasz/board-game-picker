# Auth service

Accounts, passwords, roles and tokens. The public profile (and the shelf) stays in the
[users service](../users/README.md); `auth` knows a user by the id the users service gave.

## API

`auth.AuthService` on `:50054` ([`proto/auth`](../../proto/auth/auth.proto), which also describes every error).

| RPC | What it does |
|---|---|
| `Register` | creates the user in `users`, stores the password and signs in; safe to repeat |
| `Login` | checks the password and starts a new session |
| `Refresh` | exchanges a refresh token for a new pair; the token works once |
| `Logout` | ends the session of a refresh token |
| `SetRole` | `user` or `admin`; **does not check who is asking**, the gateway must allow admins only |

### Tokens and sessions

- **Access token:** a JWT signed with Ed25519, valid for 15 minutes, claims `sub` (user id), `role`, `iat`, `exp`.
  Whoever has the public key checks it without asking `auth`. It keeps working until it expires,
  also after `Logout`, a role change or the archiving of the account.
- **Refresh token:** 32 random bytes, stored as a SHA-256 hash, valid for 7 days, used once.
- **Session:** the chain of refresh tokens of one sign-in, at most 30 days. Using a used token a second
  time means it was copied, so **the whole session is ended** and a warning is logged. Other sessions of
  the account go on, which lets many people use one demo account.

**For clients:** never send two `Refresh` calls with the same token (for example from two browser tabs),
and sign in again if the answer of a `Refresh` was lost. There is no grace period.

### Passwords

8-128 characters, no composition rules. argon2id with 12 MiB, 3 passes, 1 lane (OWASP lists it as
equivalent to 19 MiB and 2 passes). `AUTH_MAX_CONCURRENT_HASHING` bounds how many are computed at
once; further calls wait, no longer than the call itself may take (3 s). A wrong name and a wrong
password get the same answer, and an unknown name is checked against a decoy hash.

There is no account lockout (it would let anybody lock a demo account). Limiting attempts per client is
the job of the gateway, which does not exist yet.

Not included: password reset and change, e-mail, key rotation, deleting accounts. `auth` is a separate service so
that credentials, roles and tokens stay out of the public profile service (`users`).

## Configuration

Environment variables (prefix `AUTH_`):

| Variable | Default | Description |
|---|---|---|
| `AUTH_DB_HOST`, `AUTH_DB_NAME`, `AUTH_DB_USER`, `AUTH_DB_PASSWORD` | **required** | PostgreSQL |
| `AUTH_DB_PORT`, `AUTH_DB_SSLMODE` | `5432`, `disable` | PostgreSQL |
| `AUTH_JWT_PRIVATE_KEY` | **required** | Ed25519 private key, PEM (`openssl genpkey -algorithm ed25519`), a secret |
| `AUTH_USERS_ADDR` | **required** | `host:port` of the users gRPC server |
| `AUTH_USERS_TIMEOUT` | `2s` | limit of one call to users, retries included |
| `AUTH_USERS_TLS` | `false` | `true` talks TLS to users |
| `AUTH_USERS_BREAKER_{MIN_REQUESTS,FAILURE_RATIO,WINDOW,OPEN_TIMEOUT}` | `5`, `0.6`, `30s`, `30s` | circuit breaker of the users client |
| `AUTH_MAX_CONCURRENT_HASHING` | `1` | passwords hashed at once; each takes 12 MiB |
| `AUTH_MAX_IN_FLIGHT` | `100` | requests served at once; further ones get `ResourceExhausted` |
| `AUTH_GRPC_ADDR` | `:50054` | address to listen on |
| `AUTH_GRPC_REFLECTION` | `false` | gRPC server reflection, for `grpcurl` |
| `AUTH_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `AUTH_SEED_DEMO_PASSWORD`, `AUTH_SEED_ADMIN_PASSWORD` | required by `seed` | see [Demo accounts](#demo-accounts) |

Passwords and tokens are never logged.

## Local development

`make start` in the repository root runs everything. It creates the signing key and the passwords in
`.local/` (ignored by git and Docker), applies the migrations, and runs `auth seed`.

```sh
grpcurl -plaintext -d '{"username":"anna","password":"choose-your-own"}' localhost:50054 auth.AuthService/Register
grpcurl -plaintext -d '{"username":"demo.collector","password":"<AUTH_SEED_DEMO_PASSWORD from .local/seed.env>"}' \
  localhost:50054 auth.AuthService/Login
grpcurl -plaintext -d '{"refresh_token":"<from the answer>"}' localhost:50054 auth.AuthService/Refresh
```

`make help` in this directory lists the targets (`run`, `seed`, `test`, `test-integration`, ...).

## Demo accounts

`auth seed -file fixtures/users_fixture.json` gives every user of the fixture the shared demo password and
creates the account `admin`. It can be repeated (the passwords are set again). Load the users first
(`make seed`): it stops when the users service does not match the file, and when `admin` is already an
ordinary account that somebody registered. It runs from the host, not from the image.

| Account | Shelf | Shows |
|---|---|---|
| `demo.collector` | 15 owned games rated 7 or more, 2 wishes | every recommendation |
| `demo.newbie` | empty | answers for an empty shelf |
| `demo.casual` | 3 games, 2 rated 7 or more | "rate 1 more game" of rating based recommendations |

The demo password is meant to be public on a demo deployment. The admin password is a secret.

## Kubernetes

The base in `deploy/k8s/base` needs two Secrets: `auth-db` (`username`, `password`, `database-url`, as for
[users](../users/README.md#production-notes)) and `auth-keys` with the key `private-key` (the PEM file).
Locally `make k8s-up` creates both, and `make k8s-seed` creates the accounts. Migrations run as the
`auth-migrate` Job; delete it before deploying a new image.

## Memory and throughput

Hashing is the only memory-heavy work. The container is limited to 64 MiB with `GOMEMLIMIT=48MiB`.
Measured with `make loadtest-auth` (`Login`, Docker with 6 CPUs, one run of 10 s per point, fresh container):

| Requests at once | 1 | 20 | 100 | 300 (flood) |
|---|---|---|---|---|
| Logins/s | 65 | 69 | 69-70 | rest rejected |
| p50 latency | 15 ms | 290 ms | 1.4 s | - |
| Peak memory | 49 MiB | 53 MiB | 51-59 MiB | 50-57 MiB |

Nothing was killed. **The margin is thin** (up to 59 of 64 MiB). With `AUTH_MAX_CONCURRENT_HASHING=2`
one run gave 121 logins/s and a peak of 57 MiB; one run is not enough to rely on it, and hashing alone was
already close to the limit with 2 places of 19 MiB. In a flood some calls end with `DeadlineExceeded`
after waiting for a place to hash. Not measured: Kubernetes, `Register`, runs longer than 10 s.

## Project layout

```
services/auth/
├── cmd/auth/               # main: the server and the `seed` subcommand
├── internal/
│   ├── config/             # AUTH_* configuration and its validation
│   ├── domain/             # domain types
│   ├── password/           # argon2id with a bound on concurrent hashing
│   ├── token/              # access (JWT) and refresh tokens
│   ├── service/            # the rules of the five RPCs
│   ├── usersclient/        # client of users: timeout, retry, circuit breaker
│   ├── seed/               # demo accounts and the first admin
│   ├── session/            # hourly cleanup of dead sessions
│   ├── limiter/            # places for hashing and for requests in flight
│   ├── repository/         # repository interface
│   │   └── postgres/       # PostgreSQL implementation (pgx)
│   └── transport/rpc/      # gRPC server and interceptors
├── migrations/             # SQL migrations (golang-migrate format)
├── deploy/k8s/base/        # Kubernetes manifests (kustomize)
├── Dockerfile
└── Makefile
```

## Tests

```sh
make test               # unit tests
make test-integration   # repository against a real PostgreSQL (testcontainers, needs Docker)
```
