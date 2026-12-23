#!/usr/bin/env bash
#
# Builds Trestle for Linux for a release: the AppImages, the Arch package's tarballs with their
# PKGBUILD and .SRCINFO, and the runner's tarballs. The x86_64 builds run in Clu's Docker and the
# aarch64 ones in this Mac's, at the same time, in containers that are given the sources and hand
# back what they made, so neither computer needs a checkout or keeps anything but its images.
# Scripts/release.sh runs this, with the sources in a folder of their own.
#
# Usage: Scripts/release/linux.sh <sources> <folder for the builds> <version> <pkgrel> [--arch-only]
#
# --arch-only makes only the Arch tarballs, for a rebuild against a new Qt. OrbStack is started if
# it isn't running and stopped again at the end, since this Mac is short of memory.

set -euo pipefail

cd -P "$(dirname "${BASH_SOURCE[0]}")/../.."
readonly REPO_ROOT="$PWD"
source Scripts/release/common.sh

readonly SOURCE="$1" OUT="$2" VERSION="$3" PKGREL="$4" ARCH_ONLY="${5:-}"
readonly X86_HOST="${TRESTLE_LINUX_HOST:-clu-omarchy}"
readonly QT_APPIMAGE="6.12.1"
readonly X86_APPIMAGE_BASE="trestle-ubuntu-22.04:qt-6.12.1-go-1.27.5-ssl-webengine"
readonly ARM_APPIMAGE_BASE="trestle-ubuntu-24.04-arm64:qt-$QT_APPIMAGE"
readonly PACKAGING="$SOURCE/Linux/packaging"
UPDATES_SITE="$(signing_value UPDATES_SITE)"
readonly UPDATES_SITE
UPDATES_PUBLIC_KEY="$(signing_value UPDATES_PUBLIC_KEY)"
readonly UPDATES_PUBLIC_KEY

# Runs a command given as one string on the computer that builds for the architecture $1. Clu's
# login shell is fish, so the strings only hold what fish and Bash read alike.
on() {
    if [[ "$1" == x86_64 ]]; then
        ssh -o BatchMode=yes "$X86_HOST" "$2"
    else
        bash -c "$2"
    fi
}

# A tar of the paths named, without what macOS adds to files, which Linux's tar complains about.
clean_tar() {
    COPYFILE_DISABLE=1 tar -c --no-xattrs --no-mac-metadata "$@"
}

# The containers are named so a run that's stopped leaves none behind.
readonly RUN="trestle-release-$$"
stop_orbstack=""
clean_up() {
    local arch
    for arch in x86_64 aarch64; do
        on "$arch" "docker ps -q --filter name=$RUN | xargs docker rm -f" >/dev/null 2>&1 || true
    done
    if [[ -n "$stop_orbstack" ]]; then
        step "Stopping OrbStack"
        orb stop
    fi
}
trap clean_up EXIT
trap 'exit 130' INT TERM

if [[ "$(orb status)" != "Running" ]]; then
    step "Starting OrbStack"
    orb start
    stop_orbstack=1
fi
docker version >/dev/null 2>&1 || fail "Docker isn't answering here"
on x86_64 "docker version" >/dev/null 2>&1 || fail "Docker isn't answering on $X86_HOST"

# --- Images ----------------------------------------------------------------

# Makes the image $2 on $1's computer from the tar on standard input, unless it's there already.
# Arguments after them go to `docker build`.
ensure_image() {
    local arch="$1" image="$2"
    shift 2
    # Without the tar, which SSH would otherwise read.
    if on "$arch" "docker image inspect $image" </dev/null >/dev/null 2>&1; then
        cat >/dev/null
    else
        step "Building the image $image for $arch"
        on "$arch" "docker build $* -t $image -"
    fi
}

ARCHIVE_DATE="$(sed -n 's|^ARG ARCHIVE_DATE=||p' "$PACKAGING/arch/Dockerfile")"
readonly ARCHIVE_DATE
readonly X86_ARCH_BASE="trestle-arch:${ARCHIVE_DATE//\//-}"
readonly ARM_ARCH_BASE="trestle-arch-arm:latest"
readonly ARM_ROOTFS="archlinuxarm-rootfs:latest"

step "Preparing the container images"
clean_tar -C "$PACKAGING/arch" Dockerfile | ensure_image x86_64 "$X86_ARCH_BASE"

# Qt stamps a binary with the minor it was built against, and the PKGBUILD declares one for both.
arch_qt() {
    on "$1" "docker run --rm $2 pacman -Q qt6-base" | sed -E 's/^qt6-base ([0-9]+\.[0-9]+)\..*/\1/'
}
QT_MINOR="$(arch_qt x86_64 "$X86_ARCH_BASE")"
readonly QT_MINOR

old_qt="$(sed -n 's/^_qt=//p' "$PACKAGING/arch/PKGBUILD")"
[[ -z "$ARCH_ONLY" || "$QT_MINOR" != "$old_qt" ]] \
    || fail "the containers still have Qt $old_qt; move ARCHIVE_DATE in Linux/packaging/arch/Dockerfile to a day with Arch's new Qt, then commit and push that first"

docker image inspect "$ARM_ROOTFS" >/dev/null 2>&1 || bash "$PACKAGING/arch/aarch64/import-rootfs"
clean_tar -C "$PACKAGING/arch/aarch64" Dockerfile | ensure_image aarch64 "$ARM_ARCH_BASE"
# Arch Linux ARM can't be pinned to a day, so the image is brought up to date when it's behind.
if [[ "$(arch_qt aarch64 "$ARM_ARCH_BASE")" != "$QT_MINOR" ]]; then
    step "Bringing $ARM_ARCH_BASE up to date"
    docker build --no-cache -t "$ARM_ARCH_BASE" - <"$PACKAGING/arch/aarch64/Dockerfile"
fi
arm_qt="$(arch_qt aarch64 "$ARM_ARCH_BASE")"
[[ "$arm_qt" == "$QT_MINOR" ]] \
    || fail "the x86_64 container has Qt $QT_MINOR but Arch Linux ARM has $arm_qt; wait for them to agree on a Qt minor"

# Prints the name of the image $2 with QCoro, qtkeychain, and ZXing already built, on $1's computer,
# making it when their pins or the image $3 it's based on changed.
libraries_image() {
    local arch="$1" name="$2" base="$3" base_id tag older
    base_id="$(on "$arch" "docker image inspect --format {{.Id}} $base")"
    tag="$({ echo "$base_id"; cat "$PACKAGING"/libraries/* "$SOURCE/Linux/cmake/Dependencies.cmake"; } | shasum -a 256 | cut -c 1-16)"
    clean_tar -C "$PACKAGING/libraries" CMakeLists.txt Dockerfile -C "$SOURCE/Linux/cmake" Dependencies.cmake \
        | ensure_image "$arch" "$name:$tag" "--build-arg BASE=$base" >&2
    # The ones it replaces, which nothing else uses.
    older="$(on "$arch" "docker image ls --format {{.Repository}}:{{.Tag}} $name" | grep -vxF "$name:$tag" | tr '\n' ' ' || true)"
    [[ -z "$older" ]] || on "$arch" "docker image rm $older" >&2 || true
    echo "$name:$tag"
}

x86_arch_image="$(libraries_image x86_64 trestle-release-arch "$X86_ARCH_BASE")"
arm_arch_image="$(libraries_image aarch64 trestle-release-arch "$ARM_ARCH_BASE")"
if [[ -z "$ARCH_ONLY" ]]; then
    x86_appimage_tools="trestle-appimage-x86_64:qt-$QT_APPIMAGE-webengine"
    arm_appimage_tools="trestle-appimage-aarch64:qt-$QT_APPIMAGE"
    clean_tar -C "$PACKAGING/ubuntu-22.04" . | ensure_image x86_64 "$X86_APPIMAGE_BASE"
    clean_tar -C "$PACKAGING/ubuntu-24.04-arm64" . | ensure_image aarch64 "$ARM_APPIMAGE_BASE"
    clean_tar -C "$PACKAGING/appimage" . \
        | ensure_image x86_64 "$x86_appimage_tools" --build-arg "BASE=$X86_APPIMAGE_BASE" --build-arg ARCH=x86_64
    clean_tar -C "$PACKAGING/appimage" . \
        | ensure_image aarch64 "$arm_appimage_tools" --build-arg "BASE=$ARM_APPIMAGE_BASE" --build-arg ARCH=aarch64
    x86_appimage_image="$(libraries_image x86_64 trestle-release-appimage "$x86_appimage_tools")"
    arm_appimage_image="$(libraries_image aarch64 trestle-release-appimage "$arm_appimage_tools")"
fi

# --- Sources ---------------------------------------------------------------
#
# What the containers can't make themselves: the transcript's bundle, since they have no Node, and
# the runner, built once for both architectures.

step "Building the transcript and the runner"
sed -i '' -E "s/^project\(Trestle VERSION [^ ]+ /project(Trestle VERSION $VERSION /" "$SOURCE/Linux/CMakeLists.txt"
(
    cd "$SOURCE/Transcript"
    npm ci --no-audit --no-fund --silent
    npm run build --silent
)
mkdir -p "$SOURCE/Linux/build/transcript"
cp "$SOURCE"/Transcript/build/bundle/{index.html,transcript.css,transcript.js,quickLook.html,quickLook.css,quickLook.js} \
    "$SOURCE/Linux/build/transcript/"
TRESTLE_UPDATES_FEED="https://$UPDATES_SITE/linux-runner-appcast.xml" TRESTLE_UPDATES_KEY="$UPDATES_PUBLIC_KEY" \
    "$SOURCE/Scripts/build-runner-linux.sh" "$VERSION"

# --- Builds ----------------------------------------------------------------

mkdir -p "$OUT"

source_tar() {
    clean_tar -C "$SOURCE" Linux LICENSE "build/runner-linux/$1"
}

# Runs the script $4 in a new container from the image $3 on $1's computer, with standard input
# unpacked in a folder of its own, `$w`, and prints what the script does. Not as root, since
# WebEngine's sandbox refuses to start as root. The script can hold no single quotes.
in_container() {
    local arch="$1" name="$2" image="$3" script="$4" options="${5:-}"
    on "$arch" "docker run --rm -i --name $RUN-$name --user 1000:1000 --env HOME=/tmp $options $image sh -c 'w=\$(mktemp -d) && tar -x -C \$w && cd \$w && $script'"
}

tarball() {
    echo "$OUT/trestle-$VERSION-$PKGREL-$1.tar.zst"
}

build_arch() {
    source_tar "$1" | in_container "$1" arch "$2" \
        'Linux/bin/package-arch $w/out.tar.zst >&2 && cat out.tar.zst' >"$(tarball "$1")"
}

build_appimage() {
    local arch="$1" image="$2" made="$OUT/appimage-$1"
    mkdir -p "$made"
    # Docker's own seccomp filter refuses the user namespaces WebEngine's sandbox is made of, which
    # the check needs, so this container runs without it.
    source_tar "$arch" | in_container "$arch" appimage "$image" \
        'Linux/bin/package-appimage $w/out/Trestle.AppImage >&2 && Linux/bin/check-appimage $w/out/Trestle.AppImage >&2 && tar -c -C out .' \
        "--security-opt seccomp=unconfined -e TRESTLE_UPDATES_FEED=https://$UPDATES_SITE/linux-appcast.xml -e TRESTLE_UPDATES_KEY=$UPDATES_PUBLIC_KEY" \
        | tar -x -C "$made"
    mv "$made/Trestle.AppImage" "$OUT/Trestle-$VERSION-$arch.AppImage"
    mv "$made/Trestle.qt-source.txt" "$OUT/Trestle-$VERSION-$arch.qt-source.txt"
    rmdir "$made"
    [[ "$arch" != x86_64 ]] || check_on_clu "Trestle-$VERSION-$arch.AppImage"
}

# Starts the x86_64 AppImage on Clu itself, whose libraries are newer than those of the container
# that built it, to see that what it bundles gets along with them.
check_on_clu() {
    clean_tar -C "$OUT" "$1" -C "$SOURCE/Linux/bin" check-appimage-keyring \
        | on x86_64 "sh -c 'w=\$(mktemp -d) && trap \"rm -rf \$w\" EXIT && tar -x -C \$w && \$w/check-appimage-keyring \$w/$1'" >&2
}

# Runs a build in the background, with its log beside the builds.
names=()
pids=()
start() {
    local name="$1" log="$OUT/$1.log"
    shift
    (
        set -euo pipefail
        SECONDS=0
        "$@" 2>"$log"
        echo "built $name in $((SECONDS / 60)):$(printf '%02d' $((SECONDS % 60)))"
    ) &
    names+=("$name")
    pids+=("$!")
}

build_x86() {
    build_arch x86_64 "$x86_arch_image"
}

# One after the other, since this Mac's Docker has too little memory for two at once.
build_arm() {
    build_arch aarch64 "$arm_arch_image"
    [[ -n "$ARCH_ONLY" ]] || build_appimage aarch64 "$arm_appimage_image"
}

step "Building on $X86_HOST and here, with logs in $OUT"
start x86_64-arch build_x86
[[ -n "$ARCH_ONLY" ]] || start x86_64-appimage build_appimage x86_64 "$x86_appimage_image"
start aarch64 build_arm

failed=""
for index in "${!pids[@]}"; do
    wait "${pids[index]}" || failed+=" ${names[index]}"
done
for name in $failed; do
    echo "error: $name failed; the end of $OUT/$name.log:" >&2
    tail -n 30 "$OUT/$name.log" >&2
done
[[ -z "$failed" ]] || exit 1

if [[ -z "$ARCH_ONLY" ]]; then
    step "Packing the runner's tarballs"
    for arch in x86_64 aarch64; do
        top="trestle-$VERSION-$arch"
        # GNU tar's options for names and owners aren't in macOS's.
        clean_tar -C "$SOURCE/build/runner-linux/$arch" . | in_container aarch64 pack "$arm_arch_image" \
            "tar -c -z --transform \"s|^\\./|$top/|;s|^\\.\$|$top|\" --owner=0 --group=0 --numeric-owner --sort=name ." \
            >"$OUT/trestle-runner-$VERSION-$arch.tar.gz"
    done
fi

# A package installs these as root's, so a file others can't read is one the app can't open.
for file in "$OUT"/*.tar.zst "$OUT"/*.tar.gz; do
    [[ -e "$file" ]] || continue
    closed="$(tar -tvf "$file" | grep -vE '^(l|-......r|d......r.x)' || true)"
    [[ -z "$closed" ]] || fail "$(basename "$file") holds files only their owner can read: $closed"
done

# --- PKGBUILD --------------------------------------------------------------

step "Setting the PKGBUILD to $VERSION-$PKGREL for Qt $QT_MINOR"
readonly ARCH_FILES="$OUT/arch"
mkdir -p "$ARCH_FILES"
cp "$PACKAGING/arch/PKGBUILD" "$ARCH_FILES/PKGBUILD"
sed -i '' -E \
    -e "s/^pkgver=.*/pkgver=$VERSION/" \
    -e "s/^pkgrel=.*/pkgrel=$PKGREL/" \
    -e "s/^_qt=.*/_qt=$QT_MINOR/" \
    "$ARCH_FILES/PKGBUILD"
for arch in x86_64 aarch64; do
    sum="$(shasum -a 256 "$(tarball "$arch")" | cut -d ' ' -f 1)"
    sed -i '' -E "s/^sha256sums_$arch=.*/sha256sums_$arch=('$sum')/" "$ARCH_FILES/PKGBUILD"
done
clean_tar -C "$ARCH_FILES" PKGBUILD | in_container aarch64 srcinfo "$arm_arch_image" 'makepkg --printsrcinfo' >"$ARCH_FILES/.SRCINFO"

step "Checking the PKGBUILD makes a package from each tarball"
check_package() {
    clean_tar -C "$ARCH_FILES" PKGBUILD -C "$OUT" "$(basename "$(tarball "$1")")" \
        | in_container "$1" package "$2" 'makepkg --nodeps >&2'
}
check_package x86_64 "$x86_arch_image" >"$OUT/package-check.log" 2>&1 || { cat "$OUT/package-check.log" >&2; exit 1; }
check_package aarch64 "$arm_arch_image" >"$OUT/package-check.log" 2>&1 || { cat "$OUT/package-check.log" >&2; exit 1; }
