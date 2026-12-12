#!/usr/bin/env bash
# Deploys a kustomize overlay to a local cluster with every locally built image tagged by its
# content.
#
#   apply-with-content-tags.sh <overlay directory> <image:tag>...
#
# The cluster node keeps its own copy of an image and does not fetch a newer one under a name it
# already has, so a fixed tag like "dev" can leave an old build running. A tag made of the image
# id is new exactly when the image is new. Build with --provenance=false: otherwise the id
# changes on every build, even when nothing changed.
set -euo pipefail

overlay="$1"
shift
manifests="$(kubectl kustomize "$overlay")"

for image in "$@"; do
  repository="${image%:*}"
  id="$(docker image inspect --format '{{.Id}}' "$image")"
  id="${id#sha256:}"
  tagged="$repository:content-${id:0:12}"
  docker tag "$image" "$tagged"

  if ! grep -qE "image: ${image}\$" <<<"$manifests"; then
    echo "no manifest of $overlay uses the image $image" >&2
    exit 1
  fi
  manifests="$(sed -E "s|(image: )${image}\$|\\1${tagged}|" <<<"$manifests")"
  echo "$image -> $tagged"
done

kubectl apply -f - <<<"$manifests"
