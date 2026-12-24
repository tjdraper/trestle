#!/usr/bin/env bash
#
# Builds the Mac app for a release: a Developer ID export carrying the runner and the Claude
# adapter, notarized and stapled, zipped for Sparkle, and checked the way a downloader's Mac checks
# it. A rehearsal isn't notarized. Scripts/release.sh runs this, with the sources in a folder of
# their own.
#
# Usage: Scripts/release/mac.sh <sources> <folder to build in> <version> <zip> [--rehearsal]

set -euo pipefail

cd -P "$(dirname "${BASH_SOURCE[0]}")/../.."
readonly REPO_ROOT="$PWD"
source Scripts/release/common.sh
source Scripts/release/app-store-connect.sh

readonly SOURCE="$1" WORK_DIR="$2" VERSION="$3" ZIP="$4" REHEARSAL="${5:-}"
readonly EXPORTED="$WORK_DIR/export/$APP.app"
TEAM="$(signing_value DEVELOPMENT_TEAM)"
readonly TEAM
UPDATES_SITE="$(signing_value UPDATES_SITE)"
readonly UPDATES_SITE
UPDATES_PUBLIC_KEY="$(signing_value UPDATES_PUBLIC_KEY)"
readonly UPDATES_PUBLIC_KEY

# Prints the value of $2 in the Info.plist of the app at $1.
info_value() {
    /usr/libexec/PlistBuddy -c "Print :$2" "$1/Contents/Info.plist"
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

mkdir -p "$WORK_DIR" "$(dirname "$ZIP")"

step "Archiving"
# The version is given here rather than written into the project, which only changes once every
# platform has built. The runner the build phase builds carries it too.
xcodebuild archive \
    -project "$SOURCE/$PROJECT" \
    -scheme "$APP" \
    -configuration Release \
    -destination "generic/platform=macOS" \
    -derivedDataPath "$WORK_DIR/DerivedData" \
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

step "Checking the build"
codesign --verify --deep --strict "$EXPORTED" || fail "the app's signature doesn't verify"
check_signature "$EXPORTED" "$APP.app"
check_signature "$EXPORTED/Contents/Helpers/trestle" "the runner"
check_signature "$EXPORTED/Contents/Helpers/Trestle Terminal.app" "the terminal interface's helper"
check_signature "$EXPORTED/Contents/Resources/lines/claude/claude-agent-acp" "the Claude adapter"
# With another group than the app's, the TUI finds none of the app's pairings.
keychain_group() { codesign --display --entitlements - --xml "$1" 2>/dev/null | plutil -extract keychain-access-groups.0 raw -; }
[[ "$(keychain_group "$EXPORTED/Contents/Helpers/Trestle Terminal.app")" == "$(keychain_group "$EXPORTED")" ]] \
    || fail "the terminal interface's helper isn't in the app's keychain group"
# Under the hardened runtime, the adapter fails at startup without it (§5 of the plan).
entitlements="$(codesign --display --entitlements - --xml "$EXPORTED/Contents/Resources/lines/claude/claude-agent-acp" 2>/dev/null || true)"
grep -q "com.apple.security.cs.allow-jit" <<<"$entitlements" || fail "the Claude adapter isn't signed with allow-jit"

[[ "$(info_value "$EXPORTED" CFBundleShortVersionString)" == "$VERSION" ]] || fail "the app isn't version $VERSION"
[[ "$(info_value "$EXPORTED" CFBundleVersion)" == "$VERSION" ]] || fail "the app's build isn't $VERSION"
# The app compares the runner's build with its own, and would ask to update a runner without one
# after every update.
[[ "$("$EXPORTED/Contents/Helpers/trestle")" == "trestle $VERSION (build $VERSION)" ]] \
    || fail "the runner isn't version and build $VERSION"

# A build without these never updates, and one with another key refuses every update it's offered.
[[ "$(info_value "$EXPORTED" SUPublicEDKey)" == "$UPDATES_PUBLIC_KEY" ]] \
    || fail "the app's SUPublicEDKey isn't UPDATES_PUBLIC_KEY; check UPDATES_PUBLIC_KEY in Apple/Configuration/Signing.local.xcconfig"
[[ "$(info_value "$EXPORTED" SUFeedURL)" == "https://$UPDATES_SITE/appcast.xml" ]] \
    || fail "the app's feed is '$(info_value "$EXPORTED" SUFeedURL)'; check UPDATES_SITE in Apple/Configuration/Signing.local.xcconfig"

if [[ -z "$REHEARSAL" ]]; then
    read_asc_key
    submission="$WORK_DIR/$APP-notarization.zip"

    step "Notarizing (this waits for Apple)"
    # Plain `zip` drops the symlinks a signed bundle needs. The extended attributes macOS adds, such
    # as com.apple.provenance, are left out: ditto stores them as `._` files, which unzip tools other
    # than Archive Utility write out as real files, and Gatekeeper rejects those as unsealed contents.
    ditto -c -k --norsrc --noextattr --noacl --keepParent "$EXPORTED" "$submission"
    xcrun notarytool submit "$submission" --key "$asc_key_path" --key-id "$asc_key_id" --issuer "$asc_issuer_id" --wait

    step "Stapling"
    xcrun stapler staple "$EXPORTED"
    xcrun stapler validate "$EXPORTED"
    spctl --assess --type exec --verbose=2 "$EXPORTED"
fi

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
