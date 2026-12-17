#!/usr/bin/env bash
#
# Builds a release of Trestle for the Mac: a Developer ID export carrying the runner and the Claude
# adapter, notarized and stapled, zipped for Sparkle, checked the way a downloader's Mac checks it,
# and added to the appcast in docs/. Publishing is left to you: the script prints the commands at
# the end.
#
# With --rehearsal, builds the same things for trying an update on this Mac only. It skips the git
# checks, leaves the project and docs/ alone, doesn't notarize, and writes its appcast under
# build/rehearsal/, for a server on this Mac's loopback address. Rehearse two versions in turn,
# install the first, point it at the rehearsal feed, and let it update to the second.
#
# With --testflight, archives Trestle for iPhone and iPad from the working tree, at the project's
# version and the next build number, and uploads it to TestFlight for internal testers.
#
# One-time setup is in Scripts/README.md.
#
# Usage:
#   Scripts/release.sh <version>                a release to publish, such as 2026.1
#   Scripts/release.sh --rehearsal <version>    a release to try on this Mac
#   Scripts/release.sh --testflight             Trestle for iPhone and iPad, to TestFlight
#   Scripts/release.sh store-key <AuthKey_KEYID.p8> <issuer ID>
#                                               keep the notary key in the Keychain, once
#

set -euo pipefail

readonly PROJECT="Apple/Trestle.xcodeproj"
readonly APP="Trestle"
readonly GITHUB_REPO="tjdraper/trestle"
# The team's App Store Connect API key, in the login Keychain, shared with the other apps' release
# scripts.
readonly ASC_KEYCHAIN_SERVICE="${TRESTLE_ASC_KEYCHAIN_SERVICE:-App Store Connect API Key}"
readonly ASC_API="https://api.appstoreconnect.apple.com/v1"
# TestFlight builds stop opening this long after they're uploaded.
readonly TESTFLIGHT_DAYS=90
# Sparkle only downloads over HTTP or HTTPS. Plain HTTP is allowed to the loopback address, and
# every update is still checked against the Sparkle signing key.
readonly REHEARSAL_PORT="${TRESTLE_REHEARSAL_PORT:-8485}"
readonly REHEARSAL_URL="http://127.0.0.1:$REHEARSAL_PORT"

cd -P "$(dirname "${BASH_SOURCE[0]}")/.."
readonly REPO_ROOT="$PWD"
readonly PBXPROJ="$PROJECT/project.pbxproj"
readonly SIGNING_CONFIG="$REPO_ROOT/Apple/Configuration/Signing.local.xcconfig"

fail() {
    echo "error: $*" >&2
    exit 1
}

step() {
    echo
    echo "==> $*"
}

usage() {
    sed -n '/^# Usage:/,/^#$/p' "${BASH_SOURCE[0]}" | sed '$d; s/^# \{0,1\}//' >&2
    exit 2
}

# Prints the value of $2 in the Info.plist of the app at $1.
info_value() {
    /usr/libexec/PlistBuddy -c "Print :$2" "$1/Contents/Info.plist"
}

# Prints the value of the setting $1 in Signing.local.xcconfig.
signing_value() {
    sed -n "s/^[[:space:]]*$1[[:space:]]*=[[:space:]]*\([^[:space:]]*\).*/\1/p" "$SIGNING_CONFIG" | tail -n 1
}

# Fails unless the code at $1 is signed with Developer ID, the hardened runtime, and a secure
# timestamp, which notarization needs.
check_signature() {
    local signature
    codesign --verify --strict "$1" || fail "$2's signature doesn't verify"
    signature="$(codesign --display --verbose=2 "$1" 2>&1)"
    grep -q "flags=.*runtime" <<<"$signature" || fail "$2 isn't signed with the hardened runtime"
    grep -q "Authority=Developer ID Application" <<<"$signature" || fail "$2 isn't signed with Developer ID"
    grep -q "^Timestamp=" <<<"$signature" || fail "$2's signature has no secure timestamp"
}

keychain_value() {
    security find-generic-password -s "$ASC_KEYCHAIN_SERVICE" -a "$1" -w 2>/dev/null \
        || fail "the login Keychain has no \"$ASC_KEYCHAIN_SERVICE\" item for $1. Run store-key (see Scripts/README.md), or over SSH unlock the Keychain with security unlock-keychain."
}

# Items made by `security` itself are readable by it without a prompt, so this works over SSH. The
# values go through standard input, so they're never on a command line another process could read.
store_key() {
    local key_file="$1" issuer_id="$2" key_id account value
    [[ -f "$key_file" ]] || fail "$key_file isn't a file"
    key_id="$(basename "$key_file" .p8)"
    key_id="${key_id#AuthKey_}"
    [[ "$key_id" =~ ^[A-Z0-9]{10}$ ]] || fail "name the file AuthKey_<key ID>.p8, as Apple does"
    [[ "$issuer_id" =~ ^[0-9a-f-]{36}$ ]] || fail "the issuer ID should be a UUID, shown above the keys list in App Store Connect"
    for account in key-id issuer-id private-key; do
        case "$account" in
            key-id) value="$key_id" ;;
            issuer-id) value="$issuer_id" ;;
            private-key) value="$(base64 < "$key_file" | tr -d '\n')" ;;
        esac
        printf 'add-generic-password -U -s "%s" -a %s -w %s\n' "$ASC_KEYCHAIN_SERVICE" "$account" "$value" | security -i >/dev/null
    done
    echo "Stored key $key_id in the login Keychain. You can delete $key_file now."
}

# notarytool and xcodebuild only take the key as a file, so it's written somewhere private for the length of the
# run and removed on the way out, however the run ends.
read_asc_key() {
    asc_key_id="$(keychain_value key-id)"
    asc_issuer_id="$(keychain_value issuer-id)"
    asc_key_dir="$(mktemp -d)"
    trap 'rm -rf "$asc_key_dir"' EXIT
    asc_key_path="$asc_key_dir/AuthKey_$asc_key_id.p8"
    keychain_value private-key | base64 --decode > "$asc_key_path"
}

# GETs $1 from the App Store Connect API.
asc_get() {
    local token
    token="$(swift "$REPO_ROOT/Scripts/asc-token.swift" "$asc_key_path" "$asc_key_id" "$asc_issuer_id")" \
        || fail "couldn't sign an App Store Connect API token with the key in the Keychain"
    curl --silent --show-error --globoff --fail-with-body \
        -H "Authorization: Bearer $token" "$ASC_API$1"
}

send_to_testflight() {
    step "Checking prerequisites"
    [[ -f "$SIGNING_CONFIG" ]] \
        || fail "copy Apple/Configuration/Signing.template.xcconfig to Apple/Configuration/Signing.local.xcconfig and fill it in"
    for tool in jq swift; do
        command -v "$tool" >/dev/null || fail "$tool is missing"
    done
    read_asc_key

    # The project carries the version of the last Mac release, so the iPhone and iPad app never
    # claims a version the Mac app and the runner don't have.
    local version
    version="$(grep -oE 'MARKETING_VERSION = [^;]+;' "$PBXPROJ" | sort -u | sed -E 's/.* = (.*);/\1/')"
    [[ "$version" =~ ^[0-9]{4}\.[0-9]+(\.[0-9]+)?$ ]] \
        || fail "the project's MARKETING_VERSION should be one release version, got: $(tr '\n' ' ' <<<"$version")"

    # Read from the project, since the bundle ID prefix is set in each clone's own configuration.
    local bundle_id
    bundle_id="$(xcodebuild -showBuildSettings -project "$PROJECT" -scheme "$APP" -configuration Release \
        -destination "generic/platform=iOS" 2>/dev/null | awk '$1 == "PRODUCT_BUNDLE_IDENTIFIER" { print $3; exit }')"
    [[ -n "$bundle_id" && "$bundle_id" != .* ]] \
        || fail "couldn't read the app's bundle ID; check BUNDLE_ID_PREFIX in Apple/Configuration/Signing.local.xcconfig"

    if [[ -n "$(git status --porcelain)" ]]; then
        echo "The working tree has uncommitted changes. They go into this build."
    fi

    step "Checking App Store Connect"
    local app_json app_id builds_json highest build
    app_json="$(asc_get "/apps?filter[bundleId]=$bundle_id&fields[apps]=name")" \
        || fail "App Store Connect turned down the API key: $app_json"
    app_id="$(jq -r '.data[0].id // empty' <<<"$app_json")"
    [[ -n "$app_id" ]] || fail "App Store Connect has no app with bundle ID $bundle_id (see Scripts/README.md)"

    # Build numbers are a count that goes up with every upload, whatever the version, since a
    # TestFlight build is uploaded again under the same version to replace one about to expire.
    builds_json="$(asc_get "/builds?filter[app]=$app_id&sort=-uploadedDate&fields[builds]=version&limit=200")" \
        || fail "couldn't list the app's builds: $builds_json"
    highest="$(jq -r '.data[].attributes.version' <<<"$builds_json" | grep -E '^[0-9]+$' | sort -n | tail -1 || true)"
    build=$(( ${highest:-0} + 1 ))

    local work_dir="$REPO_ROOT/build/testflight"
    # Saved where Xcode's Organizer lists it, for its crash reports.
    local archive
    archive="$HOME/Library/Developer/Xcode/Archives/$(date +%Y-%m-%d)/$APP $version ($build) iOS.xcarchive"
    local build_date
    build_date="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
    local auth=(
        -allowProvisioningUpdates
        -authenticationKeyPath "$asc_key_path"
        -authenticationKeyID "$asc_key_id"
        -authenticationKeyIssuerID "$asc_issuer_id"
    )

    rm -rf "$work_dir" "$archive"
    mkdir -p "$work_dir"

    step "Archiving $APP $version ($build) for iPhone and iPad"
    xcodebuild archive \
        -project "$PROJECT" \
        -scheme "$APP" \
        -configuration Release \
        -destination "generic/platform=iOS" \
        -archivePath "$archive" \
        -quiet \
        "${auth[@]}" \
        MARKETING_VERSION="$version" \
        CURRENT_PROJECT_VERSION="$build" \
        TRESTLE_BUILD_DATE="$build_date"

    local plist="$archive/Products/Applications/$APP.app/Info.plist"
    [[ "$(plutil -extract CFBundleShortVersionString raw "$plist")" == "$version" ]] || fail "the archive isn't version $version"
    [[ "$(plutil -extract CFBundleVersion raw "$plist")" == "$build" ]] || fail "the archive isn't build $build"
    [[ "$(plutil -extract TrestleBuildDate raw "$plist")" == "$build_date" ]] || fail "the archive has no build date"

    echo
    read -r -p "Upload $APP $version ($build) to TestFlight for internal testers? An upload can't be undone. [y/N] " answer
    [[ "$answer" == "y" || "$answer" == "Y" ]] || fail "cancelled; nothing was uploaded"

    # Internal only: the iPhone and iPad app is never sent to App Review, and other people build
    # their own (§2 of the plan).
    cat > "$work_dir/ExportOptions.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>method</key><string>app-store-connect</string>
    <key>destination</key><string>upload</string>
    <key>signingStyle</key><string>automatic</string>
    <key>uploadSymbols</key><true/>
    <key>manageAppVersionAndBuildNumber</key><false/>
    <key>testFlightInternalTestingOnly</key><true/>
</dict>
</plist>
EOF

    step "Uploading to TestFlight"
    xcodebuild -exportArchive \
        -archivePath "$archive" \
        -exportOptionsPlist "$work_dir/ExportOptions.plist" \
        -exportPath "$work_dir/export" \
        "${auth[@]}"

    cat <<EOF

Uploaded $APP $version ($build). It shows in the TestFlight app once Apple has processed it, and
stops opening on $(date -v+"${TESTFLIGHT_DAYS}"d "+%B %-d, %Y").
EOF
}

# --- Arguments -------------------------------------------------------------

rehearsal=""
case "${1:-}" in
    store-key)
        [[ $# -eq 3 ]] || usage
        store_key "$2" "$3"
        exit 0
        ;;
    --rehearsal)
        rehearsal=1
        shift
        ;;
    --testflight)
        [[ $# -eq 1 ]] || usage
        send_to_testflight
        exit 0
        ;;
esac
[[ $# -eq 1 ]] || usage
readonly REHEARSAL="$rehearsal"
readonly VERSION="$1"

# CFBundleVersion is the version too, and Sparkle and the app's runner check compare it, so it
# has to be plain numbers.
[[ "$VERSION" =~ ^[0-9]{4}\.[0-9]+(\.[0-9]+)?$ ]] \
    || fail "the version must be YYYY.N or YYYY.N.P, such as 2026.1, got '$VERSION'"

# Written by hand, and published as-is: embedded in the appcast and used for the GitHub release.
readonly RELEASE_NOTES_PATH="docs/release-notes/$VERSION.md"
readonly RELEASE_NOTES="$REPO_ROOT/$RELEASE_NOTES_PATH"

if [[ -n "$REHEARSAL" ]]; then
    readonly WORK_DIR="$REPO_ROOT/build/rehearsal/$VERSION"
    readonly APPCAST="$REPO_ROOT/build/rehearsal/appcast.xml"
else
    readonly WORK_DIR="$REPO_ROOT/build/release/$VERSION"
    readonly APPCAST="$REPO_ROOT/docs/appcast.xml"
fi
readonly EXPORTED="$WORK_DIR/export/$APP.app"
readonly ZIP="$WORK_DIR/appcast/$APP-$VERSION.zip"

# --- Preflight -------------------------------------------------------------

step "Checking prerequisites"

[[ -f "$SIGNING_CONFIG" ]] \
    || fail "copy Apple/Configuration/Signing.template.xcconfig to Apple/Configuration/Signing.local.xcconfig and fill it in"
readonly TEAM="$(signing_value DEVELOPMENT_TEAM)"
readonly UPDATES_SITE="$(signing_value UPDATES_SITE)"
[[ -n "$TEAM" ]] || fail "set DEVELOPMENT_TEAM in Apple/Configuration/Signing.local.xcconfig"
[[ -n "$UPDATES_SITE" ]] || fail "set UPDATES_SITE in Apple/Configuration/Signing.local.xcconfig, or every release would never update"

if [[ -z "$REHEARSAL" ]]; then
    # This version's notes may be uncommitted, since they go in with the release commit.
    [[ -z "$(git status --porcelain -uall | grep -v "^?? $RELEASE_NOTES_PATH\$")" ]] \
        || fail "the working tree has changes; commit or stash them first"

    branch="$(git rev-parse --abbrev-ref HEAD)"
    upstream="$(git rev-parse --abbrev-ref '@{upstream}' 2>/dev/null)" \
        || fail "$branch has no upstream branch, so there is nothing to tag against"

    git fetch --quiet --tags

    # The build number is the version, so a released version can never be rebuilt under the same name.
    ! git rev-parse --verify --quiet "refs/tags/v$VERSION" >/dev/null \
        || fail "v$VERSION is already tagged; pick a new version"

    # The tag has to land on the commit this build came from, so nothing else may be unpushed.
    [[ "$(git rev-list --count "$upstream..HEAD")" == "0" ]] \
        || fail "$branch is ahead of $upstream; push before releasing"
    [[ "$(git rev-list --count "HEAD..$upstream")" == "0" ]] \
        || fail "$branch is behind $upstream; pull before releasing"
fi

security find-identity -v -p codesigning | grep -q "Developer ID Application" \
    || fail "no Developer ID Application certificate in the keychain (see Scripts/README.md)"

if [[ -z "$REHEARSAL" ]]; then
    read_asc_key
    notary_key=(--key "$asc_key_path" --key-id "$asc_key_id" --issuer "$asc_issuer_id")

    # Apple's reason is the only clue to most refusals, such as an agreement waiting to be accepted.
    if ! notary_check="$(xcrun notarytool history "${notary_key[@]}" --output-format json 2>&1)"; then
        echo "$notary_check" >&2
        fail "Apple's notary service turned down the API key in the Keychain (see Scripts/README.md)"
    fi
fi

SPARKLE_BIN="$("$REPO_ROOT/Scripts/sparkle-tools.sh")"
readonly SPARKLE_BIN
SPARKLE_PUBLIC_KEY="$("$SPARKLE_BIN/generate_keys" -p 2>/dev/null)" \
    || fail "no Sparkle signing key in the keychain (see Scripts/README.md)"
readonly SPARKLE_PUBLIC_KEY

# Last, so a run that stops here has already confirmed everything else is in order.
if [[ -z "$REHEARSAL" ]]; then
    if [[ ! -f "$RELEASE_NOTES" ]]; then
        mkdir -p "$(dirname "$RELEASE_NOTES")"
        : > "$RELEASE_NOTES"
        cat <<EOF

Everything else is ready, but $VERSION has no release notes. Write them in the file below and run
this again. Sparkle shows them as Markdown when it offers the update.

$RELEASE_NOTES

EOF
        exit 1
    fi
    [[ -n "$(tr -d '[:space:]' < "$RELEASE_NOTES")" ]] \
        || fail "the release notes are empty; write them before releasing: $RELEASE_NOTES"
fi

# --- Build -----------------------------------------------------------------

rm -rf "$WORK_DIR"
mkdir -p "$WORK_DIR" "$(dirname "$ZIP")"

if [[ -z "$REHEARSAL" ]]; then
    step "Setting version $VERSION"
    # CFBundleVersion is what Sparkle compares. Keeping it equal to the marketing version leaves one
    # number to reason about, at the cost of needing a new version to rebuild a released one.
    sed -i '' -E "s/MARKETING_VERSION = [^;]+;/MARKETING_VERSION = $VERSION;/g" "$PBXPROJ"
    sed -i '' -E "s/CURRENT_PROJECT_VERSION = [^;]+;/CURRENT_PROJECT_VERSION = $VERSION;/g" "$PBXPROJ"
fi

step "Archiving"
# The version is also given here, so a rehearsal builds it without changing the project, and the
# runner the build phase builds carries it too.
xcodebuild archive \
    -project "$PROJECT" \
    -scheme "$APP" \
    -configuration Release \
    -destination "generic/platform=macOS" \
    -archivePath "$WORK_DIR/$APP.xcarchive" \
    -allowProvisioningUpdates \
    -quiet \
    MARKETING_VERSION="$VERSION" \
    CURRENT_PROJECT_VERSION="$VERSION"

step "Exporting a Developer ID build"
# Written here, since the team ID stays out of the repository.
cat > "$WORK_DIR/ExportOptions.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>destination</key><string>export</string>
    <key>method</key><string>developer-id</string>
    <key>signingStyle</key><string>automatic</string>
    <key>teamID</key><string>$TEAM</string>
</dict>
</plist>
EOF
xcodebuild -exportArchive \
    -archivePath "$WORK_DIR/$APP.xcarchive" \
    -exportOptionsPlist "$WORK_DIR/ExportOptions.plist" \
    -exportPath "$WORK_DIR/export" \
    -allowProvisioningUpdates \
    -quiet

# --- Checks ----------------------------------------------------------------

step "Checking the build"
codesign --verify --deep --strict "$EXPORTED" || fail "the app's signature doesn't verify"
check_signature "$EXPORTED" "$APP.app"
check_signature "$EXPORTED/Contents/Helpers/trestle" "the runner"
check_signature "$EXPORTED/Contents/Resources/lines/claude/claude-agent-acp" "the Claude adapter"
# Under the hardened runtime, the adapter fails at startup without it (§5 of the plan).
codesign --display --entitlements - --xml "$EXPORTED/Contents/Resources/lines/claude/claude-agent-acp" 2>/dev/null \
    | grep -q "com.apple.security.cs.allow-jit" || fail "the Claude adapter isn't signed with allow-jit"

[[ "$(info_value "$EXPORTED" CFBundleShortVersionString)" == "$VERSION" ]] || fail "the app isn't version $VERSION"
[[ "$(info_value "$EXPORTED" CFBundleVersion)" == "$VERSION" ]] || fail "the app's build isn't $VERSION"
# The app compares the runner's build with its own, and would ask to update a runner without one
# after every update.
[[ "$("$EXPORTED/Contents/Helpers/trestle")" == "trestle $VERSION (build $VERSION)" ]] \
    || fail "the runner isn't version and build $VERSION"

# A build without these never updates, and one with another key refuses every update it's offered.
[[ "$(info_value "$EXPORTED" SUPublicEDKey)" == "$SPARKLE_PUBLIC_KEY" ]] \
    || fail "the app's SUPublicEDKey doesn't match the Sparkle key in the keychain; check UPDATES_PUBLIC_KEY in Apple/Configuration/Signing.local.xcconfig"
[[ "$(info_value "$EXPORTED" SUFeedURL)" == "https://$UPDATES_SITE/appcast.xml" ]] \
    || fail "the app's feed is '$(info_value "$EXPORTED" SUFeedURL)'; check UPDATES_SITE in Apple/Configuration/Signing.local.xcconfig"

# --- Notarize --------------------------------------------------------------

if [[ -z "$REHEARSAL" ]]; then
    submission="$WORK_DIR/$APP-notarization.zip"

    step "Notarizing (this waits for Apple)"
    # Plain `zip` drops the symlinks a signed bundle needs. The extended attributes macOS adds, such
    # as com.apple.provenance, are left out: ditto stores them as `._` files, which unzip tools other
    # than Archive Utility write out as real files, and Gatekeeper rejects those as unsealed contents.
    ditto -c -k --norsrc --noextattr --noacl --keepParent "$EXPORTED" "$submission"
    xcrun notarytool submit "$submission" "${notary_key[@]}" --wait

    step "Stapling"
    xcrun stapler staple "$EXPORTED"
    xcrun stapler validate "$EXPORTED"
    spctl --assess --type exec --verbose=2 "$EXPORTED"
fi

# --- Zip -------------------------------------------------------------------

step "Zipping"
# The ticket has to be inside the zip Sparkle and browsers download, so it's made from the
# stapled app.
ditto -c -k --norsrc --noextattr --noacl --keepParent "$EXPORTED" "$ZIP"

step "Checking the zip as a downloader's Mac would"
[[ "$(zipinfo -1 "$ZIP" | grep -c '\._' || true)" == "0" ]] || fail "the zip holds ._ files, which Gatekeeper rejects"
unzipped="$WORK_DIR/unzipped"
rm -rf "$unzipped"
mkdir -p "$unzipped"
unzip -q "$ZIP" -d "$unzipped"
codesign --verify --deep --strict "$unzipped/$APP.app" || fail "the unzipped app's signature doesn't verify"
if [[ -z "$REHEARSAL" ]]; then
    xattr -w com.apple.quarantine "0081;00000000;Safari;" "$unzipped/$APP.app"
    spctl -a -vv -t exec "$unzipped/$APP.app" 2>&1 | tee "$WORK_DIR/gatekeeper.log"
    grep -q "accepted" "$WORK_DIR/gatekeeper.log" || fail "Gatekeeper doesn't accept the downloaded app"
fi
rm -rf "$unzipped"

# --- Appcast ---------------------------------------------------------------

step "Adding $VERSION to the appcast"
stage="$(dirname "$ZIP")"
# generate_appcast pairs notes with an archive by file name, and keeps the items already in the
# appcast.
if [[ -n "$REHEARSAL" ]]; then
    echo "Rehearsal of $VERSION." > "$stage/$APP-$VERSION.md"
    download_prefix="$REHEARSAL_URL/$VERSION/appcast/"
else
    cp "$RELEASE_NOTES" "$stage/$APP-$VERSION.md"
    download_prefix="https://github.com/$GITHUB_REPO/releases/download/v$VERSION/"
fi
mkdir -p "$(dirname "$APPCAST")"
[[ -f "$APPCAST" ]] && cp "$APPCAST" "$stage/appcast.xml"

"$SPARKLE_BIN/generate_appcast" \
    --download-url-prefix "$download_prefix" \
    --embed-release-notes \
    --link "https://github.com/$GITHUB_REPO" \
    -o "$stage/appcast.xml" \
    "$stage"

cp "$stage/appcast.xml" "$APPCAST"

# --- Next steps ------------------------------------------------------------

bundle_id="$(info_value "$EXPORTED" CFBundleIdentifier)"

if [[ -n "$REHEARSAL" ]]; then
    cat <<EOF

Built rehearsal $VERSION in $WORK_DIR. Nothing was notarized, committed, or published.

To install it, as a first install would, quit Trestle and run:

  ditto "$EXPORTED" /Applications/$APP.app

To have the installed app update from the rehearsal appcast instead of the published one, point it
there, then serve the appcast on this Mac's loopback address while you try the update. The server
keeps the terminal until you stop it with Control-C, so run it last, or in a terminal of its own:

  defaults write $bundle_id SUFeedURL "$REHEARSAL_URL/appcast.xml"
  python3 -m http.server --bind 127.0.0.1 --directory "$REPO_ROOT/build/rehearsal" $REHEARSAL_PORT

and to go back to the published one:

  defaults delete $bundle_id SUFeedURL
EOF
    exit 0
fi

cat <<EOF

Built and notarized $APP $VERSION.

  $ZIP

Publish in this order. The tag lands on the release commit, and the download goes live before the
appcast points at it:

  git add "$PBXPROJ" docs && git commit -m "Release $VERSION"
  git tag v$VERSION
  git push origin v$VERSION
  gh release create v$VERSION "$ZIP" --repo $GITHUB_REPO --title "$VERSION" --verify-tag --notes-file $RELEASE_NOTES_PATH
  git push

If you stop here, undo the version and the appcast entry with:

  git checkout -- "$PBXPROJ" docs

Then send $VERSION for iPhone and iPad to TestFlight from the release commit:

  Scripts/release.sh --testflight
EOF
