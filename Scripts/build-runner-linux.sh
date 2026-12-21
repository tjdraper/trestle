#!/bin/bash
#
# Builds the static trestle binary for Linux on x86_64 and arm64 in the Ubuntu 22.04 container
# the Linux app is built in, and puts each next to the Claude line and that architecture's
# adapter, as the runner finds them:
#
#   build/runner-linux/<x86_64|aarch64>/trestle
#   build/runner-linux/<x86_64|aarch64>/lines/claude/{claude-agent-acp,manifest.json,plugin/}
#
# The AppImage, the Arch package, and the runner's tarball carry these. The version defaults to the
# working tree's git description. A release sets TRESTLE_UPDATES_FEED and TRESTLE_UPDATES_KEY, the
# feed `trestle update` reads and the update key's public half; without them it never updates.
#
# Usage: Scripts/build-runner-linux.sh [version]

set -euo pipefail

cd -P "$(dirname "$0")/.."

version="${1:-$(git describe --tags --always --dirty)}"
out="build/runner-linux"
image="trestle-ubuntu-22.04:qt-6.12.1-go-1.27.5-ssl"

docker image inspect "$image" > /dev/null 2>&1 ||
    docker build -t "$image" Linux/packaging/ubuntu-22.04

# Go's caches live in the build folder, so a second run downloads and compiles only what changed.
docker run --rm --user "$(id -u):$(id -g)" --env HOME=/tmp \
    --env GOMODCACHE=/src/build/go-ubuntu/mod --env GOCACHE=/src/build/go-ubuntu/cache \
    --env CGO_ENABLED=0 --env GOOS=linux \
    --volume "$PWD:/src" --workdir /src/Runner "$image" \
    sh -c '
        set -eu
        for arch in amd64:x86_64 arm64:aarch64; do
            GOARCH="${arch%%:*}" go build -trimpath -buildvcs=false \
                -ldflags "-X main.version=$1 -X main.updatesFeed=$3 -X main.updatesKey=$4" \
                -o "/src/$2/${arch##*:}/trestle" ./cmd/trestle
        done
    ' build "$version" "$out" "${TRESTLE_UPDATES_FEED:-}" "${TRESTLE_UPDATES_KEY:-}"

Scripts/fetch-claude-adapter.sh linux-x64 "$out/x86_64/lines/claude"
Scripts/fetch-claude-adapter.sh linux-arm64 "$out/aarch64/lines/claude"

for arch in x86_64 aarch64; do
    # A binary that links anything needs an interpreter, which a static one doesn't have.
    if file "$out/$arch/trestle" | grep -q 'interpreter'; then
        echo "error: $out/$arch/trestle isn't static" >&2
        exit 1
    fi
done
echo "Built trestle $version in $out"
