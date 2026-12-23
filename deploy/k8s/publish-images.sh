#!/usr/bin/env bash
# Builds every image of the system for linux/amd64 and pushes it to ghcr.io/<account>.
#
#   publish-images.sh <github account> <tag>
#
# Run it from the repository root, logged in to the registry (docker login ghcr.io). The images are
# built for amd64 because the server is, whatever machine builds them (an Apple Silicon laptop is arm64).
# Make the packages public in GitHub (or give the cluster a pull secret), or the server cannot pull them.
set -euo pipefail

account="${1:?usage: publish-images.sh <github account> <tag>}"
tag="${2:?usage: publish-images.sh <github account> <tag>}"
prefix="ghcr.io/${account}/game-night"

build() {
  local name="$1"
  shift
  docker buildx build --platform linux/amd64 --provenance=false --push -t "${prefix}-${name}:${tag}" "$@"
}

build catalog -f services/catalog/Dockerfile .
build catalog-migrate -f services/catalog/Dockerfile --target migrate .
build users -f services/users/Dockerfile .
build users-migrate -f services/users/Dockerfile --target migrate .
build recommendgame -f services/recommendgame/Dockerfile .
build auth -f services/auth/Dockerfile .
build auth-migrate -f services/auth/Dockerfile --target migrate .
build gateway -f services/gateway/Dockerfile .
build web web
echo "pushed ${prefix}-*:${tag}"
