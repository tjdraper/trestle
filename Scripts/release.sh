#!/usr/bin/env bash
#
# Releases Trestle for every platform from one commit, under one tag, with one set of notes. It
# builds the Mac app and the aarch64 Linux builds here and the x86_64 Linux builds on Clu, all at
# once, then writes the release commit's changes: the version, the feeds in docs/, and the PKGBUILD.
# It publishes nothing: it prints the commands at the end. If any platform fails to build, nothing
# in the repository has changed.
#
# With --rehearsal, builds the same things for trying an update, from the working tree. It skips the
# git checks, changes nothing outside build/rehearsal/, and doesn't notarize. Its feeds are for a
# server on this Mac's loopback address.
#
# With --testflight and a version, archives Trestle for iPhone and iPad from that release's tag and
# uploads it to TestFlight, with the release notes as What to Test. Without a version, it's built
# from the working tree, for trying a change on a device.
#
# With --rebuild, builds the latest release's Arch tarballs again with a new pkgrel, for when Arch
# moves to a new Qt minor.
#
# One-time setup is in Scripts/README.md.
#
# Usage:
#   Scripts/release.sh <version>                a release to publish, such as 2026.9
#   Scripts/release.sh --rehearsal <version>    a release to try
#   Scripts/release.sh --testflight [<version>] Trestle for iPhone and iPad, to TestFlight
#   Scripts/release.sh --rebuild <version>      the Arch tarballs, for a new Qt minor
#   Scripts/release.sh store-key <AuthKey_KEYID.p8> <issuer ID>
#                                               keep the notary key in the Keychain, once
#

set -euo pipefail

cd -P "$(dirname "${BASH_SOURCE[0]}")/.."
readonly REPO_ROOT="$PWD"
source Scripts/release/common.sh
source Scripts/release/app-store-connect.sh
source Scripts/tested-code.sh

# Sparkle only downloads over HTTP or HTTPS. Plain HTTP is allowed to the loopback address, and
# every update is still checked against the update key.
readonly REHEARSAL_PORT="${TRESTLE_REHEARSAL_PORT:-8485}"
readonly REHEARSAL_URL="http://127.0.0.1:$REHEARSAL_PORT"
readonly LINUX_HOST="${TRESTLE_LINUX_HOST:-clu-omarchy}"
# Where its test records are, from its home folder.
readonly LINUX_CHECKOUT="${TRESTLE_LINUX_CHECKOUT:-git/trestle}"
# App Store Connect takes no more in What to Test.
readonly NOTES_LIMIT=4000

readonly ARCH_PACKAGING="Linux/packaging/arch"
readonly MAC_FEED="appcast.xml" LINUX_FEED="linux-appcast.xml" RUNNER_FEED="linux-runner-appcast.xml"

usage() {
    sed -n '/^# Usage:/,/^#$/p' "${BASH_SOURCE[0]}" | sed '$d; s/^# \{0,1\}//' >&2
    exit 2
}

# --- Checks ----------------------------------------------------------------

check_version() {
    # CFBundleVersion is the version too, and Sparkle and the app's runner check compare it, so it
    # has to be plain numbers.
    [[ "$1" =~ ^[0-9]{4}\.[0-9]+(\.[0-9]+)?$ ]] \
        || fail "the version must be YYYY.N or YYYY.N.P, such as 2026.1, got '$1'"
}

# The commit built has to be on main, with nothing unpushed, since the release commit goes on top.
check_main() {
    [[ "$(git rev-parse --abbrev-ref HEAD)" == main ]] || fail "releases are made from main"
    git fetch --quiet --tags origin main
    [[ "$(git rev-parse HEAD)" == "$(git rev-parse origin/main)" ]] \
        || fail "main isn't in step with GitHub; push or pull before releasing"
}

# Prints each part that hasn't passed its tests on this Mac or on Clu, as it is in the commit $1,
# or in `worktree`.
untested_parts() {
    local from="$1" part hash records
    for part in $(tested_parts mac); do
        hash="$(code_hashes "$from" "$part")" || return 1
        has_record "$part" "$hash" || echo "$(part_title "$part"), on this Mac"
    done
    for part in $(tested_parts linux); do
        hash="$(code_hashes "$from" "$part")" || return 1
        records="$(ssh -o BatchMode=yes "$LINUX_HOST" "cat $LINUX_CHECKOUT/.git/trestle-tested/$part 2>/dev/null; true" </dev/null)" || return 1
        grep -q "^$hash " <<<"$records" || echo "$(part_title "$part"), on $LINUX_HOST"
    done
}

check_builders() {
    check_signing_config
    [[ -n "$(signing_value DEVELOPMENT_TEAM)" ]] || fail "set DEVELOPMENT_TEAM in Apple/Configuration/Signing.local.xcconfig"
    [[ -n "$(signing_value UPDATES_SITE)" ]] || fail "set UPDATES_SITE in Apple/Configuration/Signing.local.xcconfig, or every release would never update"
    for tool in docker orb npm go python3; do
        command -v "$tool" >/dev/null || fail "$tool is missing"
    done
    ssh -o BatchMode=yes "$LINUX_HOST" true </dev/null 2>/dev/null \
        || fail "can't reach $LINUX_HOST over SSH without a password (TRESTLE_LINUX_HOST picks another)"
}

# The key every update is signed with, for the Mac and Linux alike.
check_update_key() {
    SPARKLE_BIN="$(Scripts/sparkle-tools.sh)"
    [[ "$("$SPARKLE_BIN/generate_keys" -p 2>/dev/null)" == "$(signing_value UPDATES_PUBLIC_KEY)" ]] \
        || fail "the Sparkle key in the Keychain isn't UPDATES_PUBLIC_KEY in Apple/Configuration/Signing.local.xcconfig (see Scripts/README.md)"
}

# In a shell of its own, which deletes the key's file as it ends.
check_notary_key() (
    read_asc_key
    # Apple's reason is the only clue to most refusals, such as an agreement waiting to be accepted.
    if ! answer="$(xcrun notarytool history --key "$asc_key_path" --key-id "$asc_key_id" --issuer "$asc_issuer_id" --output-format json 2>&1)"; then
        echo "$answer" >&2
        fail "Apple's notary service turned down the API key in the Keychain (see Scripts/README.md)"
    fi
)

# Written by hand, and published as they are, so they're the last thing checked: a run that stops
# here has already confirmed everything else is in order.
check_notes() {
    if [[ ! -f "$NOTES" ]]; then
        mkdir -p "$(dirname "$NOTES")"
        : > "$NOTES"
        cat <<END

Everything else is ready, but $VERSION has no release notes. Write them in the file below and run
this again. They're Markdown, and one set for every platform, so an item for only some of them says
which.

$REPO_ROOT/$NOTES

END
        exit 1
    fi
    [[ -n "$(tr -d '[:space:]' < "$NOTES")" ]] || fail "the release notes are empty; write them before releasing: $NOTES"
    (($(LC_ALL=en_US.UTF-8 wc -m < "$NOTES") <= NOTES_LIMIT)) \
        || fail "the release notes are over $NOTES_LIMIT characters, the most TestFlight shows: $NOTES"
}

# --- Feeds -----------------------------------------------------------------

# Adds the Mac app's zip to its feed. generate_appcast pairs notes with an archive by file name, and
# keeps the items already in the feed.
add_to_mac_feed() {
    local stage
    stage="$(dirname "$MAC_ZIP")"
    cp "$NOTES_TO_EMBED" "$stage/$APP-$VERSION.md"
    [[ ! -f "$FEEDS/$MAC_FEED" ]] || cp "$FEEDS/$MAC_FEED" "$stage/appcast.xml"
    "$SPARKLE_BIN/generate_appcast" \
        --download-url-prefix "$MAC_DOWNLOADS/" \
        --embed-release-notes \
        --link "https://github.com/$GITHUB_REPO" \
        -o "$stage/appcast.xml" \
        "$stage"
    cp "$stage/appcast.xml" "$FEEDS/$MAC_FEED"
}

# Signs the two files named after the feed, x86_64's first, and adds them to it.
add_to_linux_feed() {
    local feed="$1" title="$2" x86="$3" arm="$4" x86_signature arm_signature
    x86_signature="$("$SPARKLE_BIN/sign_update" -p "$x86")"
    arm_signature="$("$SPARKLE_BIN/sign_update" -p "$arm")"
    Scripts/release/add-to-linux-feed.py "$FEEDS/$feed" "$title" "$VERSION" "$LINUX_DOWNLOADS" "$NOTES_TO_EMBED" \
        "x86_64=$x86=$x86_signature" "aarch64=$arm=$arm_signature"
}

# --- Arguments -------------------------------------------------------------

mode=release
case "${1:-}" in
    store-key)
        [[ $# -eq 3 ]] || usage
        store_key "$2" "$3"
        exit 0
        ;;
    --testflight)
        [[ $# -le 2 ]] || usage
        [[ $# -eq 1 ]] || check_version "$2"
        exec Scripts/release/testflight.sh "${@:2}"
        ;;
    --rehearsal | --rebuild)
        mode="${1#--}"
        shift
        ;;
esac
[[ $# -eq 1 ]] || usage
check_version "$1"
readonly MODE="$mode" VERSION="$1"
readonly TAG="v$VERSION"
readonly NOTES="docs/release-notes/$VERSION.md"

# --- Rebuild ---------------------------------------------------------------

pkgbuild_value() {
    sed -n "s/^$1=//p" "$ARCH_PACKAGING/PKGBUILD"
}

if [[ "$MODE" == rebuild ]]; then
    step "Checking prerequisites"
    check_builders
    [[ -z "$(git status --porcelain)" ]] || fail "the working tree has changes; commit or stash them first"
    check_main
    git rev-parse --verify --quiet "refs/tags/$TAG" >/dev/null || fail "$TAG isn't tagged"
    [[ "$(pkgbuild_value pkgver)" == "$VERSION" ]] \
        || fail "the PKGBUILD is at $(pkgbuild_value pkgver); only the latest release can be rebuilt"
    pkgrel="$(($(pkgbuild_value pkgrel) + 1))"
    work="$REPO_ROOT/build/release/$VERSION-$pkgrel"
    rm -rf "$work"
    export_source "$TAG" "$work/source"
    # The tag's code, with main's packaging, whose ARCHIVE_DATE has the new Qt.
    rm -rf "$work/source/Linux/packaging"
    cp -R Linux/packaging "$work/source/Linux/packaging"
    Scripts/release/linux.sh "$work/source" "$work/linux" "$VERSION" "$pkgrel" --arch-only
    new_qt="$(sed -n 's/^_qt=//p' "$work/linux/arch/PKGBUILD")"
    cp "$work/linux/arch/PKGBUILD" "$work/linux/arch/.SRCINFO" "$ARCH_PACKAGING/"
    cat <<END

Rebuilt the Arch package of $VERSION for Qt $new_qt. Publish it with:

  gh release upload $TAG "$work/linux/"*.tar.zst --repo $GITHUB_REPO
  git add $ARCH_PACKAGING && git commit -m "Rebuild Linux $VERSION for Qt $new_qt"
  git push

If you stop here, undo the PKGBUILD's changes with:

  git checkout -- $ARCH_PACKAGING
END
    exit 0
fi

# --- Preflight -------------------------------------------------------------

step "Checking prerequisites"
check_builders
security find-identity -v -p codesigning | grep -q "Developer ID Application" \
    || fail "no Developer ID Application certificate in the keychain (see Scripts/README.md)"
check_update_key

if [[ "$MODE" == rehearsal ]]; then
    readonly WORK_DIR="$REPO_ROOT/build/rehearsal/$VERSION"
    readonly FEEDS="$REPO_ROOT/build/rehearsal"
    readonly MAC_DOWNLOADS="$REHEARSAL_URL/$VERSION/appcast"
    readonly LINUX_DOWNLOADS="$REHEARSAL_URL/$VERSION/linux"
    build_from=worktree
    untested="$(untested_parts worktree)" || fail "couldn't read the test records"
    [[ -z "$untested" ]] || printf 'A release of this code would be refused, since these have no passing test record:\n%s\n' "$(sed 's/^/  /' <<<"$untested")"
else
    readonly WORK_DIR="$REPO_ROOT/build/release/$VERSION"
    readonly FEEDS="$REPO_ROOT/docs"
    readonly MAC_DOWNLOADS="https://github.com/$GITHUB_REPO/releases/download/$TAG"
    readonly LINUX_DOWNLOADS="$MAC_DOWNLOADS"
    # This version's notes may be uncommitted, since they go in with the release commit.
    [[ -z "$(git status --porcelain -uall | grep -v "^?? $NOTES\$")" ]] \
        || fail "the working tree has changes; commit or stash them first"
    check_main
    # The build number is the version, so a released version can never be rebuilt under the same name.
    ! git rev-parse --verify --quiet "refs/tags/$TAG" >/dev/null || fail "$TAG is already tagged; pick a new version"
    build_from="$(git rev-parse HEAD)"
    untested="$(untested_parts "$build_from")" || fail "couldn't read the test records"
    [[ -z "$untested" ]] || fail "these haven't passed their tests as they are in this commit; run Scripts/build-and-test.sh there:
$(sed 's/^/  /' <<<"$untested")"
    check_notary_key
    check_notes
fi
readonly build_from
readonly MAC_ZIP="$WORK_DIR/appcast/$APP-$VERSION.zip"
readonly LINUX_DIR="$WORK_DIR/linux"

# --- Build -----------------------------------------------------------------

rm -rf "$WORK_DIR"
mkdir -p "$WORK_DIR/appcast"
if [[ -f "$NOTES" ]]; then
    cp "$NOTES" "$WORK_DIR/notes.md"
else
    printf 'Rehearsal of %s.\n' "$VERSION" > "$WORK_DIR/notes.md"
fi
readonly NOTES_TO_EMBED="$WORK_DIR/notes.md"

step "Preparing the sources"
# One copy each, since both builds write the transcript's bundle and the runner into theirs.
export_source "$build_from" "$WORK_DIR/mac-source"
export_source "$build_from" "$WORK_DIR/linux-source"

step "Building for the Mac and Linux, with logs in $WORK_DIR"
SECONDS=0
mac_options=()
[[ "$MODE" != rehearsal ]] || mac_options=(--rehearsal)
time_taken() { printf '%d:%02d' $((SECONDS / 60)) $((SECONDS % 60)); }
(
    Scripts/release/mac.sh "$WORK_DIR/mac-source" "$WORK_DIR/mac" "$VERSION" "$MAC_ZIP" ${mac_options[@]+"${mac_options[@]}"} \
        >"$WORK_DIR/mac.log" 2>&1
    echo "built the Mac app in $(time_taken)"
) &
mac_build=$!
(
    Scripts/release/linux.sh "$WORK_DIR/linux-source" "$LINUX_DIR" "$VERSION" 1 >"$WORK_DIR/linux.log" 2>&1
    echo "built for Linux in $(time_taken)"
) &
linux_build=$!
stop_tree() {
    local child
    for child in $(pgrep -P "$1"); do stop_tree "$child"; done
    kill "$1" 2>/dev/null || true
}
# Only the Linux build's own script is told to stop, since it takes its containers with it.
stop_builds() {
    trap - INT TERM
    stop_tree "$mac_build"
    pkill -TERM -P "$linux_build" || true
    wait
    exit 130
}
trap stop_builds INT TERM

failed=""
wait "$mac_build" || failed+=" mac"
wait "$linux_build" || failed+=" linux"
trap - INT TERM
for name in $failed; do
    echo "error: the build failed; the end of $WORK_DIR/$name.log:" >&2
    tail -n 40 "$WORK_DIR/$name.log" >&2
done
[[ -z "$failed" ]] || exit 1
# Gigabytes, and nothing after this reads them.
rm -rf "$WORK_DIR/mac-source" "$WORK_DIR/linux-source" "$WORK_DIR/mac/DerivedData"

# --- The release commit's changes ------------------------------------------

if [[ "$MODE" == release ]]; then
    [[ "$(git rev-parse HEAD)" == "$build_from" ]] \
        || fail "main moved during the build, so the release commit would hold code that wasn't built; run this again"
    [[ -z "$(git status --porcelain -- "$PBXPROJ" docs "$ARCH_PACKAGING" | grep -v "^?? $NOTES\$")" ]] \
        || fail "the files the release writes changed during the build; undo that and run this again"
    cmp -s "$NOTES" "$NOTES_TO_EMBED" || fail "the release notes changed during the build; run this again"
fi

step "Signing the updates and adding them to the feeds"
add_to_mac_feed
add_to_linux_feed "$LINUX_FEED" "Trestle for Linux" \
    "$LINUX_DIR/Trestle-$VERSION-x86_64.AppImage" "$LINUX_DIR/Trestle-$VERSION-aarch64.AppImage"
add_to_linux_feed "$RUNNER_FEED" "trestle for Linux" \
    "$LINUX_DIR/trestle-runner-$VERSION-x86_64.tar.gz" "$LINUX_DIR/trestle-runner-$VERSION-aarch64.tar.gz"

if [[ "$MODE" == rehearsal ]]; then
    bundle_id="$(/usr/libexec/PlistBuddy -c "Print :CFBundleIdentifier" "$WORK_DIR/mac/export/$APP.app/Contents/Info.plist")"
    cat <<END

Built rehearsal $VERSION in $WORK_DIR, in $(time_taken). Nothing was notarized, committed, or published.

To install it on this Mac, as a first install would, quit Trestle and run:

  ditto "$WORK_DIR/mac/export/$APP.app" /Applications/$APP.app

To have an installed copy update from the rehearsal's feeds instead of the published ones, serve
them on this Mac's loopback address. The server keeps the terminal until you stop it with Control-C:

  python3 -m http.server --bind 127.0.0.1 --directory "$REPO_ROOT/build/rehearsal" $REHEARSAL_PORT

On this Mac, point the app there, and afterward back to the published feed:

  defaults write $bundle_id SUFeedURL "$REHEARSAL_URL/$MAC_FEED"
  defaults delete $bundle_id SUFeedURL

On $LINUX_HOST, reach the server through SSH, and start the AppImage with the feed's address:

  ssh -N -R $REHEARSAL_PORT:127.0.0.1:$REHEARSAL_PORT $LINUX_HOST
  env TRESTLE_UPDATES_FEED_URL=$REHEARSAL_URL/$LINUX_FEED ./Trestle.AppImage
END
    exit 0
fi

step "Writing $VERSION into the project and the PKGBUILD"
# CFBundleVersion is what Sparkle compares. Keeping it equal to the marketing version leaves one
# number to reason about, at the cost of needing a new version to rebuild a released one.
sed -i '' -E \
    -e "s/MARKETING_VERSION = [^;]+;/MARKETING_VERSION = $VERSION;/g" \
    -e "s/CURRENT_PROJECT_VERSION = [^;]+;/CURRENT_PROJECT_VERSION = $VERSION;/g" "$PBXPROJ"
cp "$LINUX_DIR/arch/PKGBUILD" "$LINUX_DIR/arch/.SRCINFO" "$ARCH_PACKAGING/"

cat <<END

Built Trestle $VERSION for every platform, in $(time_taken):

  $MAC_ZIP
$(ls "$LINUX_DIR"/*"$VERSION"* | sed 's/^/  /')

Publish in this order. The files wait in a draft, and main and the tag go up together or not at all:

  git add "$PBXPROJ" docs $ARCH_PACKAGING && git commit -m "Release $VERSION"
  git tag $TAG
  gh release create $TAG "$MAC_ZIP" "$LINUX_DIR/"*$VERSION* --repo $GITHUB_REPO --draft --target main --title "$VERSION" --notes-file $NOTES
  git push --atomic origin main $TAG
  gh release edit $TAG --repo $GITHUB_REPO --draft=false

Then send $VERSION for iPhone and iPad to TestFlight, from the tag:

  Scripts/release.sh --testflight $VERSION

If you stop before committing, undo the changes with:

  git checkout -- "$PBXPROJ" docs $ARCH_PACKAGING

If the push is refused because something else reached main, delete the draft, the tag, and the
commit, then pull and release again. The notes stay:

  gh release delete $TAG --repo $GITHUB_REPO --yes
  git tag -d $TAG
  git reset HEAD~1 && git checkout -- "$PBXPROJ" docs $ARCH_PACKAGING
END
