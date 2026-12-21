#!/usr/bin/env bash
#
# Builds the Linux release of a version the Mac release already tagged, from that tag: the
# AppImages, the Arch package's tarballs, and the runner's tarballs, for x86_64 here and for
# aarch64 on Ivy. Signs the AppImages and the runner's tarballs with the update key, adds them to
# docs/linux-appcast.xml and docs/linux-runner-appcast.xml, and writes the version and checksums
# into the PKGBUILD. Publishing is left to you: the script prints the commands at the end.
#
#   Scripts/release-linux.sh <version>            after Scripts/release.sh <version> is pushed
#   Scripts/release-linux.sh --rebuild <version>  the Arch tarballs again, with a new pkgrel
#
# One version names the same code everywhere, since apps compare the runner's version with their
# own, so Linux releases share the Mac's tags and GitHub releases rather than counting their own.
#
# --rebuild is for when Arch moves to a new Qt minor: move ARCHIVE_DATE in
# Linux/packaging/arch/Dockerfile to a day that has it, commit that, and rebuild the latest
# release. The AppImages and the runner carry their own Qt or none, so they aren't rebuilt.
#
# Needs Docker, npm, makepkg, and secret-tool here, Linux/packaging/Updates.local.env, and SSH to
# Ivy and its Docker (OrbStack's). OrbStack is started if it isn't running, and stopped again at
# the end, and each build's container is removed when it's done, since Ivy is short of memory.
#
# The update key is Sparkle's, the Mac's, exported there with `generate_keys -x` and stored here:
#
#   secret-tool store --label='Trestle update key' application trestle key update < exported-key

set -euo pipefail

readonly GITHUB_REPO="tjdraper/trestle"
readonly ARM_HOST="${TRESTLE_LINUX_ARM_HOST:-ivy}"
readonly QT_APPIMAGE="6.12.1"
readonly X86_APPIMAGE_BASE="trestle-ubuntu-22.04:qt-6.12.1-go-1.27.5-ssl-webengine"
readonly ARM_APPIMAGE_BASE="trestle-ubuntu-24.04-arm64:qt-$QT_APPIMAGE"
readonly ARM_ARCH_IMAGE="trestle-arch-arm:latest"

cd "$(dirname "${BASH_SOURCE[0]}")/.."
readonly REPO_ROOT="$PWD"
readonly CONFIG="Linux/packaging/Updates.local.env"
readonly PACKAGING="Linux/packaging/arch"
readonly PKGBUILD="$PACKAGING/PKGBUILD"
readonly SRCINFO="$PACKAGING/.SRCINFO"
readonly DOCKERFILE="$PACKAGING/Dockerfile"
readonly APPIMAGE_PACKAGING="Linux/packaging/appimage"
readonly APPCAST="docs/linux-appcast.xml"
readonly RUNNER_APPCAST="docs/linux-runner-appcast.xml"
# Ed25519's PKCS #8 header, before the key's 32-byte seed, so OpenSSL can sign with Sparkle's key.
readonly KEY_HEADER='\x30\x2e\x02\x01\x00\x30\x05\x06\x03\x2b\x65\x70\x04\x22\x04\x20'

fail() {
    echo "error: $*" >&2
    exit 1
}

step() {
    echo
    echo "==> $*"
}

pkgbuild_value() {
    sed -n "s/^$1=//p" "$PKGBUILD"
}

config_value() {
    sed -n "s/^$1=//p" "$CONFIG" | tr -d '[:space:]'
}

# --- Arguments -------------------------------------------------------------

REBUILD=false
if [[ "${1:-}" == "--rebuild" ]]; then
    REBUILD=true
    shift
fi
readonly REBUILD

readonly VERSION="${1:-}"
[[ "$VERSION" =~ ^[0-9]{4}\.[0-9]+(\.[0-9]+)?$ ]] \
    || fail "usage: Scripts/release-linux.sh [--rebuild] <version>, such as 2026.8, which the Mac release tagged"
readonly TAG="v$VERSION"
readonly DOWNLOADS="https://github.com/$GITHUB_REPO/releases/download/$TAG"

# --- Preflight -------------------------------------------------------------

step "Checking prerequisites"

[[ -z "$(git status --porcelain -uall -- docs Linux/packaging)" ]] \
    || fail "docs or Linux/packaging has changes; commit or stash them first"
git fetch --quiet --tags
git rev-parse --verify --quiet "refs/tags/$TAG" >/dev/null \
    || fail "$TAG isn't tagged; release the Mac first with Scripts/release.sh $VERSION, and push its tag"

for tool in docker npm makepkg secret-tool openssl; do
    command -v "$tool" >/dev/null || fail "$tool is needed"
done
ssh -o BatchMode=yes "$ARM_HOST" true 2>/dev/null \
    || fail "can't reach $ARM_HOST over SSH without a password (TRESTLE_LINUX_ARM_HOST picks another)"

update_key() {
    secret-tool lookup application trestle key update
}

if $REBUILD; then
    [[ "$(pkgbuild_value pkgver)" == "$VERSION" ]] \
        || fail "the PKGBUILD is at $(pkgbuild_value pkgver); only the latest release can be rebuilt"
    readonly PKGREL="$(($(pkgbuild_value pkgrel) + 1))"
else
    grep -q "<sparkle:version>$VERSION</sparkle:version>" "$APPCAST" 2>/dev/null \
        && fail "$VERSION is already in $APPCAST"
    readonly PKGREL=1
    [[ -f "$CONFIG" ]] || fail "copy Linux/packaging/Updates.template.env to $CONFIG and fill it in"
    readonly UPDATES_SITE="$(config_value UPDATES_SITE)"
    readonly UPDATES_PUBLIC_KEY="$(config_value UPDATES_PUBLIC_KEY)"
    [[ -n "$UPDATES_SITE" && -n "$UPDATES_PUBLIC_KEY" ]] || fail "set UPDATES_SITE and UPDATES_PUBLIC_KEY in $CONFIG"
    update_key >/dev/null 2>&1 || fail "the update key isn't in the Secret Service; see the top of this script"
    step "Checking the update key is the one the apps trust"
    [[ "$({ printf "$KEY_HEADER"; update_key | base64 -d; } | openssl pkey -inform DER -pubout -outform DER | tail -c 32 | base64)" \
        == "$UPDATES_PUBLIC_KEY" ]] || fail "the update key's public half isn't UPDATES_PUBLIC_KEY in $CONFIG"
fi

# OrbStack is left as it was found: started for the build and stopped again if it wasn't running.
if [[ "$(ssh "$ARM_HOST" orb status)" != "Running" ]]; then
    step "Starting OrbStack on $ARM_HOST"
    ssh "$ARM_HOST" orb start
    trap 'echo; echo "==> Stopping OrbStack on $ARM_HOST"; ssh "$ARM_HOST" orb stop' EXIT
fi
ssh "$ARM_HOST" docker version >/dev/null 2>&1 || fail "Docker isn't answering on $ARM_HOST"

# --- Builders --------------------------------------------------------------

readonly ARCHIVE_DATE="$(sed -n 's|^ARG ARCHIVE_DATE=||p' "$DOCKERFILE")"
readonly X86_ARCH_IMAGE="trestle-arch:${ARCHIVE_DATE//\//-}"

step "Preparing the x86_64 Arch container for $ARCHIVE_DATE"
docker image inspect "$X86_ARCH_IMAGE" >/dev/null 2>&1 || docker build -t "$X86_ARCH_IMAGE" "$PACKAGING"
readonly X86_QT="$(docker run --rm "$X86_ARCH_IMAGE" pacman -Q qt6-base)"

# Qt stamps a binary with the minor it was built against, and the PKGBUILD declares one for both.
qt_minor() {
    sed -E 's/^qt6-base ([0-9]+\.[0-9]+)\..*/\1/' <<<"$1"
}
readonly QT_MINOR="$(qt_minor "$X86_QT")"

arm_qt() {
    ssh "$ARM_HOST" docker run --rm "$ARM_ARCH_IMAGE" pacman -Q qt6-base
}

build_arm_image() {
    ssh "$ARM_HOST" docker image inspect archlinuxarm-rootfs:latest >/dev/null 2>&1 \
        || ssh "$ARM_HOST" bash -s <"$PACKAGING/aarch64/import-rootfs"
    ssh "$ARM_HOST" docker build "$@" -t "$ARM_ARCH_IMAGE" - <"$PACKAGING/aarch64/Dockerfile"
}

step "Preparing the aarch64 Arch image on $ARM_HOST"
ssh "$ARM_HOST" docker image inspect "$ARM_ARCH_IMAGE" >/dev/null 2>&1 || build_arm_image
ARM_QT="$(arm_qt)"
# Arch Linux ARM can't be pinned to a day, so the image is brought up to date when it's behind.
if [[ "$(qt_minor "$ARM_QT")" != "$QT_MINOR" ]]; then
    step "Updating it from $ARM_QT"
    build_arm_image --no-cache
    ARM_QT="$(arm_qt)"
fi
readonly ARM_QT
[[ "$(qt_minor "$ARM_QT")" == "$QT_MINOR" ]] \
    || fail "the x86_64 container has $X86_QT but Arch Linux ARM has $ARM_QT; wait for them to agree on a Qt minor"

if $REBUILD; then
    [[ "$QT_MINOR" != "$(pkgbuild_value _qt)" ]] \
        || fail "the container still has Qt $QT_MINOR; move ARCHIVE_DATE in $DOCKERFILE to a day with Arch's new Qt first"
fi

# --- Sources ---------------------------------------------------------------
#
# The tag's sources, with what the containers can't make themselves: the transcript's bundle, since
# they have no Node, and the runner, built once for both architectures.

readonly STAGE_DIR="$REPO_ROOT/build/release-linux/$VERSION-$PKGREL"
readonly SOURCE_DIR="$STAGE_DIR/source"
rm -rf "$STAGE_DIR"
mkdir -p "$SOURCE_DIR"

step "Preparing the sources of $TAG"
git archive "$TAG" -- Linux Protocol Runner Transcript Lines Scripts LICENSE | tar -x -C "$SOURCE_DIR"
sed -i -E "s/^project\(Trestle VERSION [^ ]+ /project(Trestle VERSION $VERSION /" "$SOURCE_DIR/Linux/CMakeLists.txt"
(
    cd "$SOURCE_DIR/Transcript"
    npm ci --no-audit --no-fund --silent
    npm run build --silent
)
mkdir -p "$SOURCE_DIR/Linux/build/transcript"
cp "$SOURCE_DIR"/Transcript/build/bundle/{index.html,transcript.css,transcript.js,quickLook.html,quickLook.css,quickLook.js} \
    "$SOURCE_DIR/Linux/build/transcript/"

step "Building the runner"
FEED_SITE="${UPDATES_SITE:-}"
(
    cd "$SOURCE_DIR"
    TRESTLE_UPDATES_FEED="${FEED_SITE:+https://$FEED_SITE/linux-runner-appcast.xml}" \
        TRESTLE_UPDATES_KEY="${UPDATES_PUBLIC_KEY:-}" Scripts/build-runner-linux.sh "$VERSION"
)

# What a builder for one architecture needs, as a tar on its standard input.
source_tar() {
    tar -c -C "$SOURCE_DIR" Linux Protocol LICENSE "build/runner-linux/$1"
}

# Not root: WebEngine's sandbox refuses to start as root, and the transcript's tests need it.
readonly AS_USER="--user 1000:1000 --env HOME=/tmp"

# Take the source on standard input and give what they made on standard output, so neither
# builder needs this repository or a shared folder. They have no single quotes, so they pass
# through Ivy's login shell, which is fish, inside single quotes.
readonly ARCH_BUILDER='w=$(mktemp -d) && trap "rm -rf $w" EXIT && tar -x -C $w && $w/Linux/bin/package-arch $w/out.tar.zst >&2 && cat $w/out.tar.zst'
readonly APPIMAGE_BUILDER='w=$(mktemp -d) && trap "rm -rf $w" EXIT && tar -x -C $w && $w/Linux/bin/package-appimage $w/out/Trestle.AppImage >&2 && tar -c -C $w/out .'

tarball() {
    echo "$STAGE_DIR/trestle-$VERSION-$PKGREL-$1.tar.zst"
}

step "Building the x86_64 Arch tarball"
source_tar x86_64 | docker run --rm -i $AS_USER "$X86_ARCH_IMAGE" sh -c "$ARCH_BUILDER" >"$(tarball x86_64)"

step "Building the aarch64 Arch tarball on $ARM_HOST"
source_tar aarch64 | ssh "$ARM_HOST" "docker run --rm -i $AS_USER $ARM_ARCH_IMAGE sh -c '$ARCH_BUILDER'" >"$(tarball aarch64)"

# --- AppImages and the runner's tarballs ----------------------------------

appimage() {
    echo "$STAGE_DIR/Trestle-$VERSION-$1.AppImage"
}

runner_tarball() {
    echo "$STAGE_DIR/trestle-runner-$VERSION-$1.tar.gz"
}

# Unpacks a builder's output, naming the AppImage and its Qt source notes for the architecture.
unpack_appimage() {
    local arch="$1" out="$STAGE_DIR/appimage-$1"
    mkdir -p "$out"
    tar -x -C "$out"
    mv "$out/Trestle.AppImage" "$(appimage "$arch")"
    mv "$out/Trestle.qt-source.txt" "$STAGE_DIR/Trestle-$VERSION-$arch.qt-source.txt"
    rmdir "$out"
}

if ! $REBUILD; then
    readonly APPIMAGE_FEED="https://$UPDATES_SITE/linux-appcast.xml"
    readonly APPIMAGE_ENV="-e TRESTLE_UPDATES_FEED=$APPIMAGE_FEED -e TRESTLE_UPDATES_KEY=$UPDATES_PUBLIC_KEY"

    step "Building the x86_64 AppImage"
    docker image inspect "$X86_APPIMAGE_BASE" >/dev/null 2>&1 \
        || docker build -t "$X86_APPIMAGE_BASE" Linux/packaging/ubuntu-22.04
    readonly X86_APPIMAGE_IMAGE="trestle-appimage-x86_64:qt-$QT_APPIMAGE-webengine"
    docker image inspect "$X86_APPIMAGE_IMAGE" >/dev/null 2>&1 \
        || docker build --build-arg BASE="$X86_APPIMAGE_BASE" --build-arg ARCH=x86_64 \
            -t "$X86_APPIMAGE_IMAGE" "$APPIMAGE_PACKAGING"
    # shellcheck disable=SC2086 # AS_USER and APPIMAGE_ENV are several arguments, none with spaces.
    source_tar x86_64 | docker run --rm -i $AS_USER $APPIMAGE_ENV "$X86_APPIMAGE_IMAGE" sh -c "$APPIMAGE_BUILDER" | unpack_appimage x86_64

    step "Building the aarch64 AppImage on $ARM_HOST"
    ssh "$ARM_HOST" docker image inspect "$ARM_APPIMAGE_BASE" >/dev/null 2>&1 \
        || tar -c -C Linux/packaging/ubuntu-24.04-arm64 . | ssh "$ARM_HOST" docker build -t "$ARM_APPIMAGE_BASE" -
    readonly ARM_APPIMAGE_IMAGE="trestle-appimage-aarch64:qt-$QT_APPIMAGE"
    ssh "$ARM_HOST" docker image inspect "$ARM_APPIMAGE_IMAGE" >/dev/null 2>&1 \
        || tar -c -C "$APPIMAGE_PACKAGING" . | ssh "$ARM_HOST" docker build --build-arg BASE="$ARM_APPIMAGE_BASE" \
            --build-arg ARCH=aarch64 -t "$ARM_APPIMAGE_IMAGE" -
    source_tar aarch64 | ssh "$ARM_HOST" "docker run --rm -i $AS_USER $APPIMAGE_ENV $ARM_APPIMAGE_IMAGE sh -c '$APPIMAGE_BUILDER'" \
        | unpack_appimage aarch64

    step "Packing the runner's tarballs"
    for arch in x86_64 aarch64; do
        top="trestle-$VERSION-$arch"
        tar -c -z -f "$(runner_tarball "$arch")" -C "$SOURCE_DIR/build/runner-linux/$arch" \
            --transform "s|^\./|$top/|;s|^\.$|$top|" --owner=0 --group=0 --numeric-owner --sort=name .
    done

    # --- Feeds -----------------------------------------------------------------

    sign() {
        { printf "$KEY_HEADER"; update_key | base64 -d; } \
            | openssl pkeyutl -sign -inkey /dev/stdin -keyform DER -rawin -in "$1" | base64 -w0
    }

    # Adds an item for this version to a feed, newest first, as Sparkle's generate_appcast writes
    # the Mac's, making the feed when it's the first.
    add_to_feed() {
        local feed="$1" title="$2" name="$3" enclosures="" file
        for arch in x86_64 aarch64; do
            file="$("$name" "$arch")"
            enclosures+="
            <enclosure sparkle:os=\"linux-$arch\" url=\"$DOWNLOADS/$(basename "$file")\" length=\"$(stat -c %s "$file")\" type=\"application/octet-stream\" sparkle:edSignature=\"$(sign "$file")\"/>"
        done
        [[ -f "$feed" ]] || cat >"$feed" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<rss xmlns:sparkle="http://www.andymatuschak.org/xml-namespaces/sparkle" version="2.0">
    <channel>
        <title>$title</title>
    </channel>
</rss>
EOF
        ITEM="        <item>
            <title>$VERSION</title>
            <pubDate>$(LC_ALL=C date -R)</pubDate>
            <link>https://github.com/$GITHUB_REPO/releases/tag/$TAG</link>
            <sparkle:version>$VERSION</sparkle:version>
            <sparkle:shortVersionString>$VERSION</sparkle:shortVersionString>$enclosures
        </item>" python3 -c '
import os, sys
path, title = sys.argv[1], "<title>" + sys.argv[2] + "</title>\n"
feed = open(path).read()
assert feed.count(title) == 1
open(path, "w").write(feed.replace(title, title + os.environ["ITEM"] + "\n"))
' "$feed" "$title"
    }

    step "Signing the AppImages and the runner's tarballs, and adding them to the feeds"
    NEW_FEEDS=""
    for feed in "$APPCAST" "$RUNNER_APPCAST"; do
        [[ -f "$feed" ]] || NEW_FEEDS+=" $feed"
    done
    add_to_feed "$APPCAST" "Trestle for Linux" appimage
    add_to_feed "$RUNNER_APPCAST" "trestle for Linux" runner_tarball
fi

# --- PKGBUILD --------------------------------------------------------------

step "Setting the PKGBUILD to $VERSION-$PKGREL for Qt $QT_MINOR"
sed -i -E \
    -e "s/^pkgver=.*/pkgver=$VERSION/" \
    -e "s/^pkgrel=.*/pkgrel=$PKGREL/" \
    -e "s/^_qt=.*/_qt=$QT_MINOR/" \
    "$PKGBUILD"
for arch in x86_64 aarch64; do
    sum="$(sha256sum "$(tarball "$arch")" | cut -d' ' -f1)"
    sed -i -E "s/^sha256sums_$arch=.*/sha256sums_$arch=('$sum')/" "$PKGBUILD"
done
(cd "$PACKAGING" && makepkg --printsrcinfo >.SRCINFO)

step "Checking the PKGBUILD makes a package from the x86_64 tarball"
readonly CHECK_DIR="$STAGE_DIR/pkgbuild-check"
mkdir -p "$CHECK_DIR"
cp "$PKGBUILD" "$(tarball x86_64)" "$CHECK_DIR/"
(cd "$CHECK_DIR" && makepkg --force --nodeps >/dev/null)

# --- Next steps ------------------------------------------------------------

ASSETS="$(tarball x86_64) $(tarball aarch64)"
CHANGED="$PACKAGING"
if ! $REBUILD; then
    ASSETS+=" $(appimage x86_64) $(appimage aarch64) $(runner_tarball x86_64) $(runner_tarball aarch64)"
    ASSETS+=" $STAGE_DIR/Trestle-$VERSION-x86_64.qt-source.txt $STAGE_DIR/Trestle-$VERSION-aarch64.qt-source.txt"
    CHANGED+=" $APPCAST $RUNNER_APPCAST"
fi
UNDO="git checkout -- $PACKAGING"
REMOVE=""
if ! $REBUILD; then
    for feed in "$APPCAST" "$RUNNER_APPCAST"; do
        if [[ " $NEW_FEEDS " == *" $feed "* ]]; then REMOVE+=" $feed"; else UNDO+=" $feed"; fi
    done
fi
[[ -z "$REMOVE" ]] || UNDO+=" && rm$REMOVE"
readonly ASSETS CHANGED REMOVE UNDO

cat <<EOF

Built Trestle for Linux $VERSION-$PKGREL, against Qt $QT_MINOR for Arch, in:

  $STAGE_DIR

Publish in this order, so the downloads are live before the PKGBUILD and the feeds point at them:

  gh release upload $TAG $ASSETS --repo $GITHUB_REPO
  git add $CHANGED && git commit -m "$($REBUILD && echo "Rebuild Linux $VERSION for Qt $QT_MINOR" || echo "Release Linux $VERSION")"
  git push

If you stop here, undo the PKGBUILD and feed changes with:

  $UNDO
EOF
