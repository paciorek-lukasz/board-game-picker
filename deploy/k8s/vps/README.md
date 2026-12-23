# Board Game Picker on a k3s server

The whole system in one namespace, behind Traefik with a Let's Encrypt certificate. Unlike
`deploy/k8s/local`: the images come from a registry, the Secrets are created by hand on the cluster
(nothing secret is committed), the page is exposed by an Ingress over HTTPS and the cookie of the
refresh token is `Secure`.

The cluster itself (k3s, cert-manager, the `letsencrypt` issuer) is set up once, see
`website-dashboard/deploy/k8s/README.md`.

## 1. Images

Log in to the registry once (`docker login ghcr.io` with a token that may write packages), then:

```bash
make k8s-publish REGISTRY=<github account> TAG=<tag>   # builds for linux/amd64 and pushes 9 images
```

Make the packages public in GitHub (Package settings), or the server cannot pull them without a
pull secret.

## 2. Secrets (once, on the server cluster)

Point `kubectl` at the server (`kubectl config use-context <server>`), then:

```bash
kubectl apply -f deploy/k8s/vps/namespace.yaml
NS="-n board-game-picker"

kubectl $NS create secret generic postgres-admin --from-literal=password="$(openssl rand -hex 24)"

for service in catalog users auth; do
  password="$(openssl rand -hex 24)"
  kubectl $NS create secret generic "$service-db" \
    --from-literal=username="$service" --from-literal=password="$password" \
    --from-literal=database-url="postgres://$service:$password@postgres:5432/$service?sslmode=disable"
done

make auth-secrets   # creates .local/jwt.pem (the signing key) and .local/seed.env (account passwords)
kubectl $NS create secret generic auth-keys --from-file=private-key=.local/jwt.pem
kubectl $NS create configmap gateway-jwt --from-file=public-key=.local/jwt-public.pem
```

Keep `.local/jwt.pem` and `.local/seed.env` safe (a password manager): losing the key signs everybody
out, and `seed.env` holds the admin password. The database role passwords are read by PostgreSQL only
when its volume is first created, so create the Secrets before the first deploy.

## 3. Deploy

```bash
make k8s-vps-apply REGISTRY=<github account> TAG=<tag> HOST=games.example.com
kubectl -n board-game-picker rollout status statefulset/postgres deployment/gateway deployment/web
```

The migrations run as Jobs (they are deleted and recreated on every apply). The certificate is
requested when the Ingress appears; `kubectl -n board-game-picker get certificate` shows when it is ready.

## 4. Sample data and accounts (once)

Seed **before** the site is reachable from outside, or leave the DNS record for later:
`SetRole` of auth does not check the caller, and the admin account is created by the seed.

```bash
NS="-n board-game-picker"
secret() { kubectl $NS get secret "$1" -o jsonpath='{.data.password}' | base64 -d; }
make k8s-seed CATALOG_DB_PASSWORD="$(secret catalog-db)" USERS_DB_PASSWORD="$(secret users-db)" \
  AUTH_DB_PASSWORD="$(secret auth-db)"
```

It forwards the ports of the cluster to your machine, so run it from your laptop with `kubectl` pointed
at the server. Do not run it again on live data: the seed reloads the shelves of the 18 sample users and
overwrites the fixture games.

## Updating

Publish new images with a new tag and run `make k8s-vps-apply` again with that tag.

## Backups

The data lives in the volume of the `postgres` StatefulSet (k3s `local-path`, on the server disk). A
daily dump, copied off the server:

```bash
kubectl -n board-game-picker exec statefulset/postgres -- sh -c 'pg_dumpall -U postgres' | gzip > bgp-$(date +%F).sql.gz
```

Test a restore once.
