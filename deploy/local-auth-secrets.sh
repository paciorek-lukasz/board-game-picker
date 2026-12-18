#!/usr/bin/env bash
# LOCAL ONLY: creates the signing key of auth, the public key the gateway checks tokens with, and
# the passwords of the demo and admin accounts in .local/ (ignored by git and by Docker).
# The key and the passwords are kept if they exist, the public key is derived again every time,
# so it is safe to repeat.
set -euo pipefail
cd "$(dirname "$0")/.."
umask 077
mkdir -p .local
[ -f .local/.gitignore ] || echo "*" >.local/.gitignore # ignored even without the root .gitignore

if [ ! -s .local/jwt.pem ]; then
  openssl genpkey -algorithm ed25519 -out .local/jwt.pem
  echo "created .local/jwt.pem"
fi

if [ ! -s .local/seed.env ]; then
  printf 'AUTH_SEED_DEMO_PASSWORD=%s\nAUTH_SEED_ADMIN_PASSWORD=%s\n' \
    "$(openssl rand -hex 12)" "$(openssl rand -hex 16)" >.local/seed.env
  echo "created .local/seed.env (the passwords of the demo and admin accounts)"
fi

# docker compose reads the key from here; a quoted value may span several lines
printf "AUTH_JWT_PRIVATE_KEY='%s'\n" "$(cat .local/jwt.pem)" >.local/auth.env

# the gateway checks access tokens with the public half of the key; it is no secret, so it is
# derived every time from the private one and cannot get out of step with it
openssl pkey -in .local/jwt.pem -pubout -out .local/jwt-public.pem
printf "GATEWAY_JWT_PUBLIC_KEY='%s'\n" "$(cat .local/jwt-public.pem)" >.local/gateway.env
