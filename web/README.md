# Web

The page of Board Game Picker: React, TypeScript, Vite, Tailwind CSS, TanStack Query and React Router, no
server-side rendering. It talks to the gateway over `/v1` and must be served from the same address as the API:
the cookie of the refresh token is `SameSite=Strict` and the gateway has no CORS.

## Run

```sh
make start      # from the repository root: the whole system, the page on http://localhost:8081
make web-dev    # the page with hot reload on http://localhost:5173 (/v1 goes to the gateway on :8080)
```

`make web-install` installs the dependencies (Node, see `.nvmrc`). Other targets: `make web-test` (type check and
Vitest), `make web-lint`, `make web-build`, `make web-e2e` (Playwright against `make start`; all its requests come from one address, so it restarts the gateway with high rate limits for the run and with the normal ones after it).

## Screens

`/` catalog with filters (kept in the address), `/games/:id` with similar games, `/login` and `/register`,
`/shelf` (owned and wishlist, rating and notes), `/recommendations`, `/tonight`, `/profile`, `/users/:username`
and `/admin/users` (admins only). A guest can browse the catalog; everything else asks to sign in.

## How it works

- The access token lives only in memory (`src/api/apiClient.ts`). After a reload the page asks `POST /v1/auth/refresh`
  for a new one with the cookie. It refreshes only after an answer with `reason: TOKEN_EXPIRED`, one refresh at a
  time, also across tabs (Web Locks).
- Errors become text in one place (`src/api/describeError.ts`).
- The demo account buttons on the sign-in page exist only when the image is built with `VITE_DEMO_PASSWORD`
  (a public demo deployment; docker compose reads it from the environment). The admin has no button.
- The light and dark theme can be switched; the choice is remembered (`localStorage`).
- What one person loaded (shelf, recommendations, profiles, admin lists) is dropped when another signs in.
- The image is nginx (not root): the files, a strict Content-Security-Policy, and a proxy of `/v1` to the gateway.
