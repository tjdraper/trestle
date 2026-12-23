#!/bin/bash
#
# What the release's scripts share: how they report, and the settings they read. Sourced by them,
# from the repository's root, in macOS's Bash 3.2.

# What's built keeps the modes it's made with, and a stricter umask, as some shells have, would leave
# it readable only by root once a package installs it.
umask 022

readonly PROJECT="Apple/Trestle.xcodeproj"
readonly PBXPROJ="$PROJECT/project.pbxproj"
readonly APP="Trestle"
readonly GITHUB_REPO="tjdraper/trestle"
readonly SIGNING_CONFIG="$REPO_ROOT/Apple/Configuration/Signing.local.xcconfig"

fail() {
    echo "error: $*" >&2
    exit 1
}

step() {
    echo
    echo "==> $*"
}

# Prints the value of the setting $1 in Signing.local.xcconfig.
signing_value() {
    sed -n "s/^[[:space:]]*$1[[:space:]]*=[[:space:]]*\([^[:space:]]*\).*/\1/p" "$SIGNING_CONFIG" | tail -n 1
}

check_signing_config() {
    [[ -f "$SIGNING_CONFIG" ]] \
        || fail "copy Apple/Configuration/Signing.template.xcconfig to Apple/Configuration/Signing.local.xcconfig and fill it in"
}

# Puts the repository's files as they are in the commit $1, or in `worktree`, in the empty folder
# $2, so a build never picks up what another session changes meanwhile.
export_source() {
    mkdir -p "$2/build"
    if [[ "$1" == worktree ]]; then
        git ls-files --cached --others --exclude-standard | while IFS= read -r path; do
            if [[ -e "$path" ]]; then printf '%s\n' "$path"; fi
        done | rsync -a --files-from=- ./ "$2/"
    else
        git archive "$1" | tar -x -C "$2"
    fi
    # Git keeps only whether a file is executable, so the working tree's other modes are its own.
    chmod -R u=rwX,go=rX "$2"
    # The adapters are checked against their pinned checksums each time they're used.
    mkdir -p "$REPO_ROOT/build/claude-adapter"
    ln -s "$REPO_ROOT/build/claude-adapter" "$2/build/claude-adapter"
    if [[ -f "$SIGNING_CONFIG" ]]; then
        cp "$SIGNING_CONFIG" "$2/Apple/Configuration/Signing.local.xcconfig"
    fi
}
