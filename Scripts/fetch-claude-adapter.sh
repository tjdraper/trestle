#!/bin/bash
#
# Fetches the standalone build of claude-agent-acp pinned in Lines/claude/adapter.env, checks the
# archive against its pinned SHA-256, and puts only claude-agent-acp, never the claude binary the
# archive also holds, in the folder given, next to a copy of the Claude line's manifest and
# of the adapter's license notices. The runner finds lines in the lines folder next to its binary.
#
# Archives are cached under build/claude-adapter, so a second run downloads nothing.
#
# Usage: Scripts/fetch-claude-adapter.sh <darwin-arm64|darwin-x64|linux-arm64|linux-x64> <folder>

set -euo pipefail

cd -P "$(dirname "$0")/.."

[[ $# -eq 2 ]] || { sed -n '/^# Usage:/s/^# //p' "$0" >&2; exit 2; }
platform="$1"
dest="$2"

# shellcheck source=/dev/null
source Lines/claude/adapter.env
sum_var="SHA256_${platform//-/_}"
expected="${!sum_var:-}"
[[ -n "$expected" ]] || { echo "error: no pinned checksum for $platform" >&2; exit 1; }

case "$platform" in
    darwin-*) archive="claude-agent-acp-$platform.zip" ;;
    linux-*) archive="claude-agent-acp-$platform.tar.gz" ;;
esac

cache="build/claude-adapter/$VERSION"
mkdir -p "$cache"
if [[ ! -f "$cache/$archive" ]]; then
    curl -fsSL -o "$cache/$archive.part" \
        "https://github.com/agentclientprotocol/claude-agent-acp/releases/download/v$VERSION/$archive"
    mv "$cache/$archive.part" "$cache/$archive"
fi

# macOS has only shasum, and Arch has only sha256sum.
if command -v sha256sum > /dev/null; then
    actual="$(sha256sum "$cache/$archive" | cut -d ' ' -f 1)"
else
    actual="$(shasum -a 256 "$cache/$archive" | cut -d ' ' -f 1)"
fi
if [[ "$actual" != "$expected" ]]; then
    rm -f "$cache/$archive"
    echo "error: $archive's SHA-256 is $actual, not the pinned $expected" >&2
    exit 1
fi

mkdir -p "$dest"
case "$archive" in
    *.zip) unzip -o -q "$cache/$archive" claude-agent-acp -d "$dest" ;;
    *.tar.gz) tar -xzf "$cache/$archive" -C "$dest" claude-agent-acp ;;
esac
chmod 755 "$dest/claude-agent-acp"
cp Lines/claude/manifest.json Lines/claude/ThirdPartyNotices.txt "$dest/"
rm -rf "$dest/plugin"
cp -R Lines/claude/plugin "$dest/plugin"
