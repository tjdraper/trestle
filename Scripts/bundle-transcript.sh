#!/bin/bash
#
# An Xcode build phase of the app, on every platform: builds the transcript (Transcript/) and copies
# its bundle into the app's resources, in Transcript/, where the session view loads it.
#
# Needs Node, from Homebrew, and the network the first time it installs the transcript's packages.

set -euo pipefail

# Xcode runs build phases with a minimal PATH.
export PATH="/opt/homebrew/bin:/usr/local/bin:$PATH"
command -v npm > /dev/null || { echo "error: npm is missing; install it with 'brew install node'" >&2; exit 1; }

repo="$(cd -P "$SRCROOT/.." && pwd)"
resources="$TARGET_BUILD_DIR/$UNLOCALIZED_RESOURCES_FOLDER_PATH/Transcript"

cd "$repo/Transcript"
[[ -d node_modules ]] || npm ci --no-audit --no-fund
npm run build --silent

rm -rf "$resources"
mkdir -p "$resources"
cp build/bundle/index.html build/bundle/transcript.js build/bundle/transcript.css "$resources/"
