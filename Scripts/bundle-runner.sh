#!/bin/bash
#
# An Xcode build phase of the Mac app: builds the trestle binary into Contents/Helpers, puts the
# Claude line and its adapter in Contents/Resources/lines/claude, signs both, and writes the
# LaunchAgent the app registers with SMAppService into Contents/Library/LaunchAgents.
#
# Xcode signs the app itself last, sealing these in, but signs nothing it didn't build, so they're
# signed here, for every architecture in ARCHS, with the hardened runtime.
#
# Needs Go, from Homebrew, and the network the first time it fetches an adapter version.

set -euo pipefail

[[ "$PLATFORM_NAME" == macosx ]] || exit 0

# Xcode runs build phases with a minimal PATH.
export PATH="/opt/homebrew/bin:/usr/local/bin:$PATH"
command -v go > /dev/null || { echo "error: Go is missing; install it with 'brew install go'" >&2; exit 1; }

repo="$(cd -P "$SRCROOT/.." && pwd)"
contents="$TARGET_BUILD_DIR/$CONTENTS_FOLDER_PATH"
# Not Contents/MacOS, where the app's own executable, Trestle, is the same file on a volume that
# ignores case.
binary="$TARGET_BUILD_DIR/$CONTENTS_FOLDER_PATH/Helpers/trestle"
line="$TARGET_BUILD_DIR/$UNLOCALIZED_RESOURCES_FOLDER_PATH/lines/claude"
work="$TARGET_TEMP_DIR/bundle-runner"

rm -rf "$work"
mkdir -p "$work" "$line" "$(dirname "$binary")"

slices=()
adapters=()
for arch in $ARCHS; do
    case "$arch" in
        arm64) goarch=arm64 adapter=darwin-arm64 ;;
        x86_64) goarch=amd64 adapter=darwin-x64 ;;
        *) echo "error: no runner build for $arch" >&2; exit 1 ;;
    esac

    # cgo builds the Keychain and LocalAuthentication code, against the app's SDK and deployment
    # target.
    (cd "$repo/Runner" && env CGO_ENABLED=1 GOOS=darwin GOARCH="$goarch" \
        CC="$(xcrun --find clang) -arch $arch" \
        CGO_CFLAGS="-isysroot $SDKROOT -mmacosx-version-min=$MACOSX_DEPLOYMENT_TARGET" \
        CGO_LDFLAGS="-isysroot $SDKROOT -mmacosx-version-min=$MACOSX_DEPLOYMENT_TARGET" \
        go build -trimpath -ldflags "-X main.version=$MARKETING_VERSION -X main.build=$CURRENT_PROJECT_VERSION" \
        -o "$work/trestle-$arch" ./cmd/trestle)
    slices+=("$work/trestle-$arch")

    "$repo/Scripts/fetch-claude-adapter.sh" "$adapter" "$work/claude-$arch"
    adapters+=("$work/claude-$arch/claude-agent-acp")
done

lipo -create -output "$binary" "${slices[@]}"
lipo -create -output "$line/claude-agent-acp" "${adapters[@]}"
cp "$repo/Lines/claude/manifest.json" "$repo/Lines/claude/ThirdPartyNotices.txt" "$line/"
# The About panel shows the trestle command's notices with the app's own.
cp "$repo/Runner/internal/licenses/ThirdPartyNotices.txt" \
    "$TARGET_BUILD_DIR/$UNLOCALIZED_RESOURCES_FOLDER_PATH/RunnerThirdPartyNotices.txt"
rm -rf "$line/plugin"
cp -R "$repo/Lines/claude/plugin" "$line/plugin"

sign=(codesign --force --sign "${EXPANDED_CODE_SIGN_IDENTITY:--}" --options runtime)
if [[ "$CONFIGURATION" == Release ]]; then
    sign+=(--timestamp)
else
    sign+=(--timestamp=none)
fi
"${sign[@]}" --identifier "$PRODUCT_BUNDLE_IDENTIFIER.trestle" "$binary"
# The adapter is a Bun binary, and JavaScriptCore leaves out SharedArrayBuffer, which the adapter
# needs at startup, unless it may JIT.
"${sign[@]}" --identifier "$PRODUCT_BUNDLE_IDENTIFIER.claude-agent-acp" \
    --entitlements "$SRCROOT/Configuration/ClaudeAdapter.entitlements" "$line/claude-agent-acp"

# AssociatedBundleIdentifiers credits the runner's privacy prompts and its Login Items entry to
# the app. Umask 077 keeps what the runner creates private to its user.
mkdir -p "$contents/Library/LaunchAgents"
cat > "$contents/Library/LaunchAgents/trestle-runner.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>$PRODUCT_BUNDLE_IDENTIFIER.runner</string>
    <key>BundleProgram</key>
    <string>Contents/Helpers/trestle</string>
    <key>ProgramArguments</key>
    <array>
        <string>trestle</string>
        <string>runner</string>
    </array>
    <key>AssociatedBundleIdentifiers</key>
    <array>
        <string>$PRODUCT_BUNDLE_IDENTIFIER</string>
    </array>
    <key>RunAtLoad</key>
    <true/>
    <key>KeepAlive</key>
    <true/>
    <key>ProcessType</key>
    <string>Interactive</string>
    <key>Umask</key>
    <integer>63</integer>
</dict>
</plist>
EOF
plutil -lint -s "$contents/Library/LaunchAgents/trestle-runner.plist"
