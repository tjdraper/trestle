# The x86_64 Arch package's build, pinned to one day of the Arch Linux Archive so
# the Qt it builds against stays put while Clu's own system moves on. The
# package declares that Qt minor as its floor, and when Arch moves to a new
# minor, ARCHIVE_DATE moves to a day that has it and the package is rebuilt
# (`Scripts/release-linux.sh --rebuild`).
FROM archlinux:base-devel-20261129.0.632636

ARG ARCHIVE_DATE=2026/11/30

# -Syuu moves every package to the archive's day, downgrading any the image has newer.
# WebEngine's version is Chromium's, not Qt's, so only qt6-base's says which Qt minor this is.
RUN echo "Server = https://archive.archlinux.org/repos/$ARCHIVE_DATE/\$repo/os/\$arch" \
        > /etc/pacman.d/mirrorlist \
    && pacman -Syuu --noconfirm \
    && pacman -S --noconfirm --needed \
        cmake ninja qt6-base qt6-declarative qt6-svg qt6-wayland qt6-webchannel qt6-webengine \
        libsecret openssl \
    && pacman -Scc --noconfirm
