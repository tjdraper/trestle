#!/bin/bash
#
# Builds, lints, and tests everything this computer can build. Fails if any step fails or logs a
# single warning, SwiftLint's and golangci-lint's included.
#
# Everywhere: tests and lints the Go module, builds the trestle binary for Linux on x86_64 and
# arm64 without cgo, and checks, bundles, and tests the transcript.
# On a Mac: also lints the Go module for macOS and builds the binary for it, builds the app for
# macOS and the iOS Simulator and TrestleKit for the iOS Simulator, and runs TrestleKit's tests.
# On Linux: also builds and tests the Linux app, on this computer and in the Ubuntu 22.04 container,
# where it's a Release build, as the AppImage's is.
#
# It runs in parts: the runner, the transcript, and this computer's app. Each part that passes is
# recorded with a hash of the files it tests (tested-code.sh), for the pre-commit hook and the
# release to check, and is skipped until one of those files changes.
#
# Usage: Scripts/build-and-test.sh [--again]
#   --again   also runs the parts whose files have already passed

set -uo pipefail

# The real path, without symlinks, so every run reaches the same build folder by the same path.
cd -P "$(dirname "$0")/.."
# shellcheck source=Scripts/tested-code.sh
source Scripts/tested-code.sh

again=
case "$*" in
    "") ;;
    --again) again=1 ;;
    *) sed -n '/^# Usage:/,/^$/s/^# \{0,1\}//p' "$0" >&2; exit 2 ;;
esac

project="Apple/Trestle.xcodeproj"
build_dir="build/build-and-test"

# Its own derived data, so the warnings-as-errors settings below don't invalidate Xcode's builds.
derived_data="$build_dir/DerivedData"

platform="$(this_platform)"
if [[ -z $platform ]]; then
    echo "error: Trestle builds on macOS and Linux only" >&2
    exit 1
fi

if [[ $platform == mac && ! -f Apple/Configuration/Signing.local.xcconfig ]]; then
    echo "error: copy Apple/Configuration/Signing.template.xcconfig to Apple/Configuration/Signing.local.xcconfig and fill it in" >&2
    exit 1
fi

tools=(go golangci-lint npm python3)
if [[ $platform == mac ]]; then
    install_hint="brew install go golangci-lint node"
else
    tools+=(cmake ninja docker)
    install_hint="sudo pacman -S --needed go golangci-lint nodejs npm python cmake ninja docker, and Qt as Linux/AGENTS.md lists"
fi
for tool in "${tools[@]}"; do
    if ! command -v "$tool" > /dev/null; then
        echo "error: $tool is missing; install it with '$install_hint'" >&2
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

run_step() {
    local name="$1" folder="$2"
    shift 2
    printf '%-20s' "$name"
    (cd "$folder" && "$@") > "$build_dir/$name.log" 2>&1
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

test_runner() {
    run_step runner-notices . Scripts/write-third-party-notices.py --check runner
    run_step go-test Runner go test -race ./...
    run_step go-lint-linux Runner env GOOS=linux golangci-lint run ./...

    # The Linux binary is static, so it runs on any distribution. cgo is for the Mac only.
    run_step go-build-linux-x86 Runner env CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o "$runner_out/linux-x86_64/trestle" ./cmd/trestle
    run_step go-build-linux-arm Runner env CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o "$runner_out/linux-aarch64/trestle" ./cmd/trestle

    if [[ $platform == mac ]]; then
        run_step go-lint-macos Runner golangci-lint run ./...
        run_step go-build-macos Runner go build -o "$runner_out/macos/trestle" ./cmd/trestle
    fi
}

test_transcript() {
    run_step transcript-install Transcript npm ci --no-audit --no-fund
    run_step transcript-check Transcript npm run check
    run_step transcript-build Transcript npm run build
    run_step transcript-test Transcript npm test
}

test_apple() {
    run_xcode_step trestle-macos -scheme Trestle -destination "platform=macOS" -configuration Debug build
    run_xcode_step trestle-ios -scheme Trestle -destination "generic/platform=iOS Simulator" -configuration Debug build
    # After a build, which fetches the packages whose notices these are.
    run_step apple-notices . Scripts/write-third-party-notices.py --check apple adapter
    run_xcode_step trestle-tests -scheme Trestle -destination "platform=macOS" test
    run_xcode_step trestlekit-ios -scheme TrestleKit -destination "generic/platform=iOS Simulator" -configuration Debug build
    run_xcode_step trestlekit-tests -scheme TrestleKit -destination "platform=macOS" test
}

test_linux() {
    # Warnings are errors in the Linux app's own build, so sharing its build folders with bin/build
    # can't let a warning pass once its file is cached.
    run_step linux-test Linux bin/test
    # After a build, which installs the transcript's packages whose notices these are.
    run_step linux-notices . Scripts/write-third-party-notices.py --check linux
    run_step linux-ubuntu Linux bin/test --ubuntu
}

failed_parts=0
for part in $(tested_parts "$platform"); do
    title="$(part_title "$part")"
    code="$(code_hashes worktree "$part")" || exit 1
    if [[ -z $again ]] && has_record "$part" "$code"; then
        echo "Skipping $title, which has passed as it is. Run with --again to test it anyway."
        continue
    fi

    failed=0
    "test_$part"
    if [[ $failed -ne 0 ]]; then
        failed_parts=1
    elif [[ "$(code_hashes worktree "$part")" == "$code" ]]; then
        add_record "$part" "$code"
    else
        echo "note: files changed while $title was being tested, so this pass isn't recorded. Run it again before you commit." >&2
    fi
done

exit $failed_parts
