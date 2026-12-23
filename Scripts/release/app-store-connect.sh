#!/bin/bash
#
# The team's App Store Connect API key, which notarizes the Mac app and uploads to TestFlight.
# Sourced after common.sh. It's kept in the login Keychain, shared with the other apps' release
# scripts.

readonly ASC_KEYCHAIN_SERVICE="${TRESTLE_ASC_KEYCHAIN_SERVICE:-App Store Connect API Key}"
readonly ASC_API="https://api.appstoreconnect.apple.com/v1"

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

# Calls the App Store Connect API at the path $1. Arguments after it go to curl, which GETs without
# any.
asc_call() {
    local path="$1" token
    shift
    token="$(swift "$REPO_ROOT/Scripts/asc-token.swift" "$asc_key_path" "$asc_key_id" "$asc_issuer_id")" \
        || fail "couldn't sign an App Store Connect API token with the key in the Keychain"
    curl --silent --show-error --globoff --fail-with-body \
        -H "Authorization: Bearer $token" "$@" "$ASC_API$path"
}
