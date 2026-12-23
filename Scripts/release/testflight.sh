#!/usr/bin/env bash
#
# Archives Trestle for iPhone and iPad, at the project's version and the next build number, and
# uploads it to TestFlight for internal testers. Given a version, it builds from that release's tag,
# and the release notes become What to Test. Without one, it builds the working tree, for trying a
# change on a device. Scripts/release.sh runs this.
#
# Usage: Scripts/release/testflight.sh [<version>]

set -euo pipefail

cd -P "$(dirname "${BASH_SOURCE[0]}")/../.."
readonly REPO_ROOT="$PWD"
source Scripts/release/common.sh
source Scripts/release/app-store-connect.sh

readonly TAGGED="${1:-}"
readonly WORK_DIR="$REPO_ROOT/build/testflight"
# TestFlight builds stop opening this long after they're uploaded.
readonly TESTFLIGHT_DAYS=90

# Gives the build $3 of the version $2 of the app $1 the release notes in $4 as its What to Test,
# waiting up to half an hour for Apple to list it. TestFlight shows plain text, so headings lose
# their marks.
set_what_to_test() {
    local app="$1" version="$2" build="$3" notes="$4" builds build_id="" localizations id body
    for _ in $(seq 60); do
        builds="$(asc_call "/builds?filter[app]=$app&filter[version]=$build&filter[preReleaseVersion.version]=$version&fields[builds]=version,processingState")" || return 1
        build_id="$(jq -r '.data[] | select(.attributes.processingState == "VALID") | .id' <<<"$builds" | head -1)"
        [[ -z "$build_id" ]] || break
        sleep 30
    done
    [[ -n "$build_id" ]] || return 1

    body="$(sed -E 's/^#+ //' "$notes" | jq -Rs '{whatsNew: .}')"
    localizations="$(asc_call "/builds/$build_id/betaBuildLocalizations")" || return 1
    id="$(jq -r '.data[] | select(.attributes.locale == "en-US") | .id' <<<"$localizations")"
    if [[ -n "$id" ]]; then
        jq -n --arg id "$id" --argjson text "$body" \
            '{data: {type: "betaBuildLocalizations", id: $id, attributes: $text}}' \
            | asc_call "/betaBuildLocalizations/$id" -X PATCH -H "Content-Type: application/json" --data-binary @- >/dev/null
    else
        jq -n --arg build "$build_id" --argjson text "$body" \
            '{data: {type: "betaBuildLocalizations", attributes: ($text + {locale: "en-US"}),
              relationships: {build: {data: {type: "builds", id: $build}}}}}' \
            | asc_call "/betaBuildLocalizations" -X POST -H "Content-Type: application/json" --data-binary @- >/dev/null
    fi
}

step "Checking prerequisites"
check_signing_config
for tool in jq swift; do
    command -v "$tool" >/dev/null || fail "$tool is missing"
done
read_asc_key

rm -rf "$WORK_DIR"
mkdir -p "$WORK_DIR"
if [[ -n "$TAGGED" ]]; then
    git fetch --quiet --tags
    git rev-parse --verify --quiet "refs/tags/v$TAGGED" >/dev/null || fail "v$TAGGED isn't tagged"
    step "Preparing the sources of v$TAGGED"
    export_source "v$TAGGED" "$WORK_DIR/source"
    cd "$WORK_DIR/source"
    [[ -s "docs/release-notes/$TAGGED.md" ]] || fail "v$TAGGED has no release notes"
elif [[ -n "$(git status --porcelain)" ]]; then
    echo "The working tree has uncommitted changes. They go into this build."
fi

# The project carries the version of the last Mac release, so the iPhone and iPad app never
# claims a version the Mac app and the runner don't have.
version="$(grep -oE 'MARKETING_VERSION = [^;]+;' "$PBXPROJ" | sort -u | sed -E 's/.* = (.*);/\1/')"
[[ "$version" =~ ^[0-9]{4}\.[0-9]+(\.[0-9]+)?$ ]] \
    || fail "the project's MARKETING_VERSION should be one release version, got: $(tr '\n' ' ' <<<"$version")"
[[ -z "$TAGGED" || "$version" == "$TAGGED" ]] || fail "v$TAGGED's project is at version $version"

# Read from the project, since the bundle ID prefix is set in each clone's own configuration.
bundle_id="$(xcodebuild -showBuildSettings -project "$PROJECT" -scheme "$APP" -configuration Release \
    -destination "generic/platform=iOS" 2>/dev/null | awk '$1 == "PRODUCT_BUNDLE_IDENTIFIER" { print $3; exit }')"
[[ -n "$bundle_id" && "$bundle_id" != .* ]] \
    || fail "couldn't read the app's bundle ID; check BUNDLE_ID_PREFIX in Apple/Configuration/Signing.local.xcconfig"

step "Checking App Store Connect"
app_json="$(asc_call "/apps?filter[bundleId]=$bundle_id&fields[apps]=name")" \
    || fail "App Store Connect turned down the API key: $app_json"
app_id="$(jq -r '.data[0].id // empty' <<<"$app_json")"
[[ -n "$app_id" ]] || fail "App Store Connect has no app with bundle ID $bundle_id (see Scripts/README.md)"

# Build numbers are a count that goes up with every upload, whatever the version, since a
# TestFlight build is uploaded again under the same version to replace one about to expire.
builds_json="$(asc_call "/builds?filter[app]=$app_id&sort=-uploadedDate&fields[builds]=version&limit=200")" \
    || fail "couldn't list the app's builds: $builds_json"
highest="$(jq -r '.data[].attributes.version' <<<"$builds_json" | grep -E '^[0-9]+$' | sort -n | tail -1 || true)"
build=$(( ${highest:-0} + 1 ))

# Saved where Xcode's Organizer lists it, for its crash reports.
archive="$HOME/Library/Developer/Xcode/Archives/$(date +%Y-%m-%d)/$APP $version ($build) iOS.xcarchive"
build_date="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
auth=(
    -allowProvisioningUpdates
    -authenticationKeyPath "$asc_key_path"
    -authenticationKeyID "$asc_key_id"
    -authenticationKeyIssuerID "$asc_issuer_id"
)

rm -rf "$archive"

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

plist="$archive/Products/Applications/$APP.app/Info.plist"
[[ "$(plutil -extract CFBundleShortVersionString raw "$plist")" == "$version" ]] || fail "the archive isn't version $version"
[[ "$(plutil -extract CFBundleVersion raw "$plist")" == "$build" ]] || fail "the archive isn't build $build"
[[ "$(plutil -extract TrestleBuildDate raw "$plist")" == "$build_date" ]] || fail "the archive has no build date"

echo
read -r -p "Upload $APP $version ($build) to TestFlight for internal testers? An upload can't be undone. [y/N] " answer
[[ "$answer" == "y" || "$answer" == "Y" ]] || fail "cancelled; nothing was uploaded"

# Internal only: the iPhone and iPad app is never sent to App Review, and other people build
# their own (§2 of the plan).
cat > "$WORK_DIR/ExportOptions.plist" <<EOF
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
    -exportOptionsPlist "$WORK_DIR/ExportOptions.plist" \
    -exportPath "$WORK_DIR/export" \
    "${auth[@]}"

cat <<EOF

Uploaded $APP $version ($build). It shows in the TestFlight app once Apple has processed it, and
stops opening on $(date -v+"${TESTFLIGHT_DAYS}"d "+%B %-d, %Y").
EOF

if [[ -n "$TAGGED" ]]; then
    step "Setting What to Test, once Apple has processed the build"
    # A failure here leaves the upload as it is, so it says what's left to do rather than what broke.
    set_what_to_test "$app_id" "$version" "$build" "docs/release-notes/$version.md" \
        || fail "the build is uploaded, but its What to Test isn't set; paste docs/release-notes/$version.md there in App Store Connect"
    echo "Set, from docs/release-notes/$version.md."
fi
