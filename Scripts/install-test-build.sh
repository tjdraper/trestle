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
# With --mac-installed, builds a Developer ID copy, swaps it in for the copy in /Applications, restarts
# the runner it carries if it's registered, and opens it. Permissions, entitlements, code signing,
# and registering the runner only behave correctly in an installed, signed build. Not notarized: a
# build made on this Mac carries no quarantine flag, so Gatekeeper never checks it.
#
# With --runner, on Linux, installs the static binary Scripts/build-runner-linux.sh builds, with the
# Claude line and its adapter in lines/claude next to it, as a systemd user unit with lingering,
# replacing the one installed last time. On the Mac, the app carries the runner and registers it.
#
# Usage:
#   Scripts/install-test-build.sh --mac       the Mac, as Xcode's Run builds it
#   Scripts/install-test-build.sh --mac-installed   the Mac, signed and in /Applications
#   Scripts/install-test-build.sh --runner    the runner, at login on this Linux computer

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

install_on_mac() {
    local work_dir="$REPO_ROOT/build/test-build"
    local archive="$work_dir/$APP.xcarchive"
    local export_dir="$work_dir/export"
    local installed_app="/Applications/$APP.app"
    local team prefix
    team="$(sed -n 's/^[[:space:]]*DEVELOPMENT_TEAM[[:space:]]*=[[:space:]]*\([^[:space:]]*\).*/\1/p' \
        "$REPO_ROOT/Apple/Configuration/Signing.local.xcconfig" | tail -n 1)"
    prefix="$(sed -n 's/^[[:space:]]*BUNDLE_ID_PREFIX[[:space:]]*=[[:space:]]*\([^[:space:]]*\).*/\1/p' \
        "$REPO_ROOT/Apple/Configuration/Signing.local.xcconfig" | tail -n 1)"
    [[ -n "$team" && -n "$prefix" ]] || fail "set DEVELOPMENT_TEAM and BUNDLE_ID_PREFIX in Apple/Configuration/Signing.local.xcconfig"

    security find-identity -v -p codesigning | grep -q "Developer ID Application" \
        || fail "no Developer ID Application certificate in the keychain"
    command -v trash >/dev/null || fail "the 'trash' command is missing; it ships with macOS 14 and later"

    rm -rf "$work_dir"
    mkdir -p "$work_dir"

    step "Archiving"
    xcodebuild archive \
        -project "$PROJECT" \
        -scheme "$APP" \
        -configuration Release \
        -destination "generic/platform=macOS" \
        -archivePath "$archive" \
        -allowProvisioningUpdates \
        -quiet

    step "Exporting a Developer ID build"
    # Written here, since the team ID stays out of the repository.
    cat > "$work_dir/ExportOptions.plist" <<EOF2
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>destination</key><string>export</string>
    <key>method</key><string>developer-id</string>
    <key>signingStyle</key><string>automatic</string>
    <key>teamID</key><string>$team</string>
</dict>
</plist>
EOF2
    xcodebuild -exportArchive \
        -archivePath "$archive" \
        -exportOptionsPlist "$work_dir/ExportOptions.plist" \
        -exportPath "$export_dir" \
        -allowProvisioningUpdates \
        -quiet
    codesign --verify --deep --strict "$export_dir/$APP.app"

    step "Quitting the installed copy"
    quit_process "the installed copy" "$installed_app/Contents/MacOS/$APP"

    step "Replacing $installed_app"
    [[ -e "$installed_app" ]] && trash "$installed_app"
    ditto "$export_dir/$APP.app" "$installed_app"

    # launchd keeps running the runner it started from the old copy until it's restarted.
    local runner="gui/$(id -u)/$prefix.Trestle.runner"
    if launchctl print "$runner" >/dev/null 2>&1; then
        step "Restarting the runner"
        launchctl kickstart -k "$runner"
    fi

    step "Opening"
    open "$installed_app"

    echo
    echo "Installed and opened a Developer ID build of the working tree."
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
    for file in trestle lines/claude/claude-agent-acp lines/claude/manifest.json lines/claude/ThirdPartyNotices.txt; do
        cp "$built/$file" "$dest/$file.new"
        mv -f "$dest/$file.new" "$dest/$file"
    done
    rm -rf "$dest/lines/claude/plugin.new"
    cp -R "$built/lines/claude/plugin" "$dest/lines/claude/plugin.new"
    rm -rf "$dest/lines/claude/plugin"
    mv "$dest/lines/claude/plugin.new" "$dest/lines/claude/plugin"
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
        --mac-installed) mac=installed ;;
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
    installed) install_on_mac ;;
esac
# On the Mac, Trestle.app registers the runner it carries with SMAppService.
[[ -z "$runner" ]] || fail "on the Mac, the app runs the runner; build it with --mac"
