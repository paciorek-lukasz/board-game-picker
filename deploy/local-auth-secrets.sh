#!/usr/bin/env bash
# LOCAL ONLY: creates the signing key of auth and the passwords of the demo and admin accounts
# in .local/ (ignored by git and by Docker). Existing files are kept, so it is safe to repeat.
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
