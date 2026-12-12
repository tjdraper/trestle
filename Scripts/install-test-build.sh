#!/usr/bin/env bash
#
# Builds the working tree and opens it where it can be tried out.
#
# With --mac, builds a Debug copy of Trestle for the Mac, as Xcode's Run does, keeping the build
# between runs so only what changed is built again, then quits the copy it built last time and
# opens the new one. Permissions, entitlements, code signing, and registering the runner only
# behave correctly in an installed, signed build, which this isn't: macOS attributes a permission
# to whatever launched the app, so a build run from Terminal or Xcode borrows their access.
#
# With --runner, builds the trestle binary, puts the Claude line and its adapter in lines/claude
# next to it, and installs it to run the runner at login, replacing the one installed last time.
# On the Mac that's a LaunchAgent, and privacy prompts for it name the Debug app, whose bundle ID
# comes from Signing.local.xcconfig. On Linux it's a systemd user unit with lingering, running the
# static binary Scripts/build-runner-linux.sh builds.
#
# Usage:
#   Scripts/install-test-build.sh --mac       the Mac, as Xcode's Run builds it
#   Scripts/install-test-build.sh --runner    the runner, at login on this computer

set -euo pipefail

readonly PROJECT="Apple/Trestle.xcodeproj"
readonly APP="Trestle"

# The real path, without symlinks, so every run reaches the same build folder by the same path, and
# the running copy it quits is matched by the path it was opened from.
cd -P "$(dirname "${BASH_SOURCE[0]}")/.."
readonly REPO_ROOT="$PWD"

fail() {
    echo "error: $*" >&2
    exit 1
}

step() {
    echo
    echo "==> $*"
}

# Prints a pattern for pkill and pgrep that matches a process started from the executable at $1.
# They take a regular expression, and the Debug app's path holds parentheses.
process_pattern() {
    printf '^%s' "$(printf '%s' "$1" | sed 's/[][\.*^$()+?{}|]/\\&/g')"
}

# Quits the process started from the executable at $2, and fails naming it $1 if it doesn't.
# Matched by path, so a copy with the same bundle ID elsewhere, such as one running from Xcode, is
# left alone.
quit_process() {
    local label="$1" pattern
    pattern="$(process_pattern "$2")"
    pkill -TERM -f "$pattern" || return 0
    for _ in {1..50}; do
        pgrep -f "$pattern" >/dev/null || return 0
        sleep 0.1
    done
    fail "$label did not quit"
}

# Prints the usage from the comment at the top, and exits with $1.
usage() {
    sed -n '/^# Usage:/,/^$/p' "${BASH_SOURCE[0]}" | sed '$d; s/^# \{0,1\}//' >&2
    exit "$1"
}

run_on_mac() {
    local derived_data="$REPO_ROOT/build/mac"
    local built_app="$derived_data/Build/Products/Debug/$APP (Debug).app"

    step "Building $APP"
    xcodebuild build \
        -project "$PROJECT" \
        -scheme "$APP" \
        -configuration Debug \
        -destination "platform=macOS,arch=$(uname -m)" \
        -derivedDataPath "$derived_data" \
        -allowProvisioningUpdates \
        -quiet

    step "Quitting the copy built last time"
    quit_process "$APP built last time" "$built_app/Contents/MacOS/$APP (Debug)"

    step "Opening"
    open "$built_app"

    echo
    echo "Built and opened a Debug build of the working tree."
}

# Prints the value of $1 in Signing.local.xcconfig.
signing_setting() {
    sed -n "s/^[[:space:]]*$1[[:space:]]*=[[:space:]]*\\([^[:space:]]*\\).*/\\1/p" \
        "$REPO_ROOT/Apple/Configuration/Signing.local.xcconfig" | tail -n 1
}

# Builds the runner and installs it as a LaunchAgent. The binary goes in the home folder, since
# a process launchd starts can't open a file on a removable volume, its own binary included,
# until someone approves a prompt for it, and the repository may be on one.
install_runner() {
    local binary="$HOME/Library/Developer/Trestle/trestle"
    local prefix team
    prefix="$(signing_setting BUNDLE_ID_PREFIX)"
    team="$(signing_setting DEVELOPMENT_TEAM)"
    [[ -n "$prefix" && -n "$team" ]] ||
        fail "set DEVELOPMENT_TEAM and BUNDLE_ID_PREFIX in Apple/Configuration/Signing.local.xcconfig"

    step "Building the runner"
    (cd "$REPO_ROOT/Runner" && go build -o "$binary" ./cmd/trestle)
    # A privacy grant such as Full Disk Access matches an ad hoc signature by its exact hash, so it
    # would be lost on every rebuild. Signed with a stable identity and identifier, it's kept.
    # codesign refuses a name that matches more than one identity.
    codesign --force --sign "Apple Development" --identifier "$prefix.trestle" "$binary"
    local signed
    signed="$(codesign -dv "$binary" 2>&1)"
    grep -qx "TeamIdentifier=$team" <<<"$signed" ||
        fail "the Apple Development identity in the keychain isn't for the team in Signing.local.xcconfig"

    step "Fetching the Claude adapter"
    local arch
    case "$(uname -m)" in
        arm64) arch=arm64 ;;
        *) arch=x64 ;;
    esac
    "$REPO_ROOT/Scripts/fetch-claude-adapter.sh" "darwin-$arch" "$(dirname "$binary")/lines/claude"

    step "Installing the runner"
    "$binary" runner install --associated-bundle-id "$prefix.Trestle.Debug"

    echo
    echo "Installed the runner at login. Read its log with:"
    echo "  log show --info --last 5m --predicate 'subsystem == \"trestle.runner\"'"
}

# Installs the static build for this computer's architecture and runs it at login. Each file is
# copied beside its old copy and renamed over it, since Linux refuses to write over a running binary.
install_runner_linux() {
    local dest="$HOME/.local/share/trestle-dev"
    local built
    built="$REPO_ROOT/build/runner-linux/$(uname -m)"

    step "Building the runner"
    "$REPO_ROOT/Scripts/build-runner-linux.sh"

    step "Installing the runner"
    mkdir -p "$dest/lines/claude"
    local file
    for file in trestle lines/claude/claude-agent-acp lines/claude/manifest.json; do
        cp "$built/$file" "$dest/$file.new"
        mv -f "$dest/$file.new" "$dest/$file"
    done
    "$dest/trestle" runner install

    echo
    echo "Installed the runner at login. Read its log with:"
    echo "  journalctl --user -u trestle-runner --since -5m"
}

[[ $# -gt 0 ]] || usage 0

mac=""
runner=""
while [[ $# -gt 0 ]]; do
    case "$1" in
        --mac) mac=debug ;;
        --runner) runner=yes ;;
        *) usage 2 ;;
    esac
    shift
done

if [[ "$(uname -s)" == Linux ]]; then
    [[ -z "$mac" ]] || fail "--mac builds on a Mac only"
    install_runner_linux
    exit 0
fi

[[ -f "$REPO_ROOT/Apple/Configuration/Signing.local.xcconfig" ]] \
    || fail "copy Apple/Configuration/Signing.template.xcconfig to Apple/Configuration/Signing.local.xcconfig and fill it in"

case "$mac" in
    debug) run_on_mac ;;
esac
if [[ -n "$runner" ]]; then
    install_runner
fi
