#!/bin/bash
#
# Which code has passed Scripts/build-and-test.sh on this computer. Sourced by that script, which
# keeps the records, by Scripts/hooks/pre-commit, and by Scripts/release.sh, which read them.
#
# A part's code is named by one hash over the files its tests read, the same whether they're in the
# working tree, staged, or in a commit, so a record made before a commit holds after it. The records
# are in .git/trestle-tested, one file per part, with a line for each hash that passed.
#
# Runs in the repository's root, and in macOS's Bash 3.2.

# The parts Scripts/build-and-test.sh tests on a computer: mac or linux.
tested_parts() {
    case "$1" in
        mac) echo "runner transcript apple" ;;
        linux) echo "runner transcript linux" ;;
    esac
}

this_platform() {
    case "$(uname -s)" in
        Darwin) echo mac ;;
        Linux) echo linux ;;
    esac
}

part_title() {
    case "$1" in
        runner) echo "the runner" ;;
        transcript) echo "the transcript" ;;
        apple) echo "the Mac, iPhone, and iPad app" ;;
        linux) echo "the Linux app" ;;
    esac
}

# Sets `part_paths` to the pathspecs of the files the part's tests read. The apps' parts leave out
# the runner, which they bundle but its own part builds and tests, and the Linux app's leaves out the
# packaging, which only a release runs.
set_part_paths() {
    case "$1" in
        runner) part_paths=(Runner Protocol Scripts/write-third-party-notices.py) ;;
        transcript) part_paths=(Transcript Protocol) ;;
        apple)
            part_paths=(Apple Transcript Protocol Lines
                Scripts/bundle-runner.sh Scripts/bundle-transcript.sh Scripts/fetch-claude-adapter.sh
                Scripts/write-third-party-notices.py)
            ;;
        linux)
            part_paths=(Linux Transcript Protocol Scripts/write-third-party-notices.py
                ':(exclude)Linux/packaging/arch' ':(exclude)Linux/packaging/appimage'
                ':(exclude)Linux/packaging/libraries' ':(exclude)Linux/packaging/ubuntu-24.04-arm64'
                ':(exclude)Linux/bin/install' ':(exclude)Linux/bin/run'
                ':(exclude)Linux/bin/package-appimage' ':(exclude)Linux/bin/package-arch'
                ':(exclude)Linux/bin/qt-notices' ':(exclude)Linux/bin/check-appimage' ':(exclude)Linux/bin/check-appimage-keyring')
            ;;
        *) echo "error: no part named $1" >&2; return 1 ;;
    esac
    part_paths+=(Scripts/build-and-test.sh ':(exclude)*.md')
}

# Prints the hash of the code each part named after the first argument tests, a line each, from
# `worktree` (tracked or not, but never what .gitignore leaves out), `staged`, or a commit.
code_hashes() (
    set -euo pipefail
    from="$1"
    shift
    scratch="$(mktemp -d)"
    trap 'rm -rf "$scratch"' EXIT

    # Git works out the hashes in an index of its own, and keeps the working tree's contents in a
    # folder of its own, so nothing in .git changes.
    case "$from" in
        staged) ;;
        worktree)
            index="$(git rev-parse --git-path index)"
            [[ ! -f "$index" ]] || cp -p "$index" "$scratch/index"
            GIT_ALTERNATE_OBJECT_DIRECTORIES="$(cd "$(git rev-parse --git-path objects)" && pwd)"
            mkdir "$scratch/objects"
            export GIT_ALTERNATE_OBJECT_DIRECTORIES GIT_OBJECT_DIRECTORY="$scratch/objects" GIT_INDEX_FILE="$scratch/index"
            git add --all
            ;;
        *)
            export GIT_INDEX_FILE="$scratch/index"
            git read-tree "$from"
            ;;
    esac

    for part in "$@"; do
        set_part_paths "$part"
        git ls-files --stage -- "${part_paths[@]}" | while read -r mode blob stage path; do
            # A release writes its version here after the tests ran, and changes nothing else.
            if [[ "$path" == Apple/Trestle.xcodeproj/project.pbxproj ]]; then
                blob="$(git cat-file blob "$blob" \
                    | sed -E 's/(MARKETING_VERSION|CURRENT_PROJECT_VERSION) = [^;]+;/\1;/' | git hash-object --stdin)"
            fi
            printf '%s %s %s %s\n' "$mode" "$blob" "$stage" "$path"
        done | git hash-object --stdin
    done
)

records_folder() {
    echo "$(git rev-parse --git-common-dir)/trestle-tested"
}

# Whether the code with hash $2 has passed the part $1 on this computer.
has_record() {
    grep -q "^$2 " "$(records_folder)/$1" 2>/dev/null
}

add_record() {
    mkdir -p "$(records_folder)"
    has_record "$1" "$2" || echo "$2 $(date -u +%Y-%m-%dT%H:%M:%SZ)" >> "$(records_folder)/$1"
}
