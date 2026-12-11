#!/bin/bash
#
# Tests and lints the Go module, builds the trestle binary for macOS and, without cgo, for Linux on
# x86_64 and arm64, builds the app for macOS and the iOS Simulator and TrestleKit for the iOS
# Simulator, and runs TrestleKit's tests. Fails if any step fails or logs a single warning,
# SwiftLint's and golangci-lint's included.
#
# Usage: Scripts/build-and-test.sh

set -uo pipefail

# The real path, without symlinks, so every run reaches the same build folder by the same path.
cd -P "$(dirname "$0")/.."

project="Apple/Trestle.xcodeproj"
build_dir="build/build-and-test"

# Its own derived data, so the warnings-as-errors settings below don't invalidate Xcode's builds.
derived_data="$build_dir/DerivedData"

if [[ ! -f Apple/Configuration/Signing.local.xcconfig ]]; then
    echo "error: copy Apple/Configuration/Signing.template.xcconfig to Apple/Configuration/Signing.local.xcconfig and fill it in" >&2
    exit 1
fi

for tool in go golangci-lint; do
    if ! command -v "$tool" > /dev/null; then
        echo "error: $tool is missing; install it with 'brew install go golangci-lint'" >&2
        exit 1
    fi
done

mkdir -p "$build_dir"

failed=0

report() {
    local name="$1" status="$2"
    local log="$build_dir/$name.log"

    # Diagnostics start a line or follow a location or tool name. Matching only those skips log
    # messages the tests print that happen to contain the word.
    # Xcode logs the App Intents line for every target that doesn't link it. It isn't about our code.
    local problems
    problems=$(grep -E '(^|[[:space:]]|: )(warning|error): ' "$log" \
        | grep -v 'Metadata extraction skipped, no AppIntents.framework dependency found' \
        | sort -u)

    if [[ $status -eq 0 && -z "$problems" ]]; then
        echo "ok"
        return
    fi

    failed=1
    echo "FAILED (log: $log)"
    if [[ -n "$problems" ]]; then
        echo "$problems" | sed 's/^/    /'
    else
        tail -n 20 "$log" | sed 's/^/    /'
    fi
}

run_go_step() {
    local name="$1"
    shift
    printf '%-20s' "$name"
    (cd Runner && "$@") > "$build_dir/$name.log" 2>&1
    report "$name" $?
}

run_xcode_step() {
    local name="$1"
    shift
    local log="$build_dir/$name.log"

    printf '%-20s' "$name"

    # Treating compiler warnings as errors stops a warning from passing once its file is cached
    # by an incremental build. SwiftLint reruns every build, so the log search catches its warnings.
    # Xcode compiles remote packages with SWIFT_SUPPRESS_WARNINGS, and the compiler refuses that
    # together with warnings as errors, so only targets whose warnings aren't suppressed get it.
    xcodebuild "$@" \
        -project "$project" \
        -derivedDataPath "$derived_data" \
        -allowProvisioningUpdates \
        'SWIFT_TREAT_WARNINGS_AS_ERRORS=$(WARNINGS_AS_ERRORS_WHEN_SUPPRESSED_$(SWIFT_SUPPRESS_WARNINGS:default=NO))' \
        WARNINGS_AS_ERRORS_WHEN_SUPPRESSED_NO=YES \
        WARNINGS_AS_ERRORS_WHEN_SUPPRESSED_YES=NO \
        GCC_TREAT_WARNINGS_AS_ERRORS=YES \
        > "$log" 2>&1
    report "$name" $?
}

runner_out="$PWD/$build_dir/runner"

run_go_step go-test go test -race ./...
run_go_step go-lint-macos golangci-lint run ./...
run_go_step go-lint-linux env GOOS=linux golangci-lint run ./...
run_go_step go-build-macos go build -o "$runner_out/macos/trestle" ./cmd/trestle

# The Linux binary is static, so it runs on any distribution. cgo is for the Mac only.
run_go_step go-build-linux-x86 env CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o "$runner_out/linux-x86_64/trestle" ./cmd/trestle
run_go_step go-build-linux-arm env CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o "$runner_out/linux-aarch64/trestle" ./cmd/trestle

run_xcode_step trestle-macos -scheme Trestle -destination "platform=macOS" -configuration Debug build
run_xcode_step trestle-ios -scheme Trestle -destination "generic/platform=iOS Simulator" -configuration Debug build
run_xcode_step trestlekit-ios -scheme TrestleKit -destination "generic/platform=iOS Simulator" -configuration Debug build
run_xcode_step trestlekit-tests -scheme TrestleKit -destination "platform=macOS" test

exit $failed
