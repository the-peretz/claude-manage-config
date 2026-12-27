#!/bin/sh
# Run from the repository root. Requires Docker with alpine:3 locally.
set -eu
dir=$(mktemp -d "$PWD/.offline.XXXXXXXX")
trap 'rm -rf "$dir"' EXIT
export CGO_ENABLED=0 GOMAXPROCS=2
go build -p 1 -o "$dir/local" ./cmd/cli
GOOS=linux GOARCH="$(docker info --format '{{.Architecture}}' | sed 's/aarch64/arm64/;s/x86_64/amd64/')" go build -p 1 -o "$dir/linux" ./cmd/cli
for target in linux windows macos; do
  "$dir/local" render examples/policy.yaml --target "$target" >"$dir/want"
  docker run --rm --pull never --network none --read-only --cap-drop ALL \
    -v "$dir/linux:/cmc:ro" -v "$PWD/examples:/input:ro" alpine:3 \
    /cmc render /input/policy.yaml --target "$target" >"$dir/got"
  cmp "$dir/want" "$dir/got"
done
