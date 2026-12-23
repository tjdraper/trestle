#!/bin/bash
#
# Builds the static trestle binary for Linux on x86_64 and arm64, on a Mac or on Linux, and puts
# each next to the Claude line and that architecture's adapter, as the runner finds them:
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

# The packages keep the modes these files are made with, and everyone has to be able to run them.
umask 022

version="${1:-$(git describe --tags --always --dirty)}"
out="build/runner-linux"

# The Go that Runner/go.mod names, whatever this computer has, so every build of a version is the
# same. The binary links nothing, so it doesn't matter which system builds it.
GOTOOLCHAIN="go$(sed -n 's/^go //p' Runner/go.mod)"
export GOTOOLCHAIN CGO_ENABLED=0 GOOS=linux
for arch in amd64:x86_64 arm64:aarch64; do
    (cd Runner && GOARCH="${arch%%:*}" go build -trimpath -buildvcs=false \
        -ldflags "-X main.version=$version -X main.updatesFeed=${TRESTLE_UPDATES_FEED:-} -X main.updatesKey=${TRESTLE_UPDATES_KEY:-}" \
        -o "../$out/${arch##*:}/trestle" ./cmd/trestle)
done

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
