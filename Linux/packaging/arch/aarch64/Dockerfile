# The aarch64 Arch package's build, run in Docker on Ivy, on Arch Linux ARM's own root
# filesystem (`import-rootfs` makes the base image). Arch Linux ARM keeps no archive to pin a
# day of, so Scripts/release-linux.sh checks this has the x86_64 container's Qt minor, and
# rebuilds it from the day's packages when it hasn't.
FROM archlinuxarm-rootfs:latest

# The root filesystem is a whole computer's. A container needs no kernel or firmware, and
# upgrading the kernel runs hooks that fail without a /boot. pacman's download sandbox needs
# Landlock, which OrbStack's kernel doesn't allow in a container, so it's off, as in Arch's
# own container images.
RUN sed -i -E 's/^#(DisableSandbox(Filesystem|Syscalls))/\1/' /etc/pacman.conf \
    && pacman-key --init \
    && pacman-key --populate archlinuxarm \
    && pacman -Rdd --noconfirm $(pacman -Qq | grep -E '^linux-(aarch64|firmware)') \
    && pacman -Syu --noconfirm \
    && pacman -S --noconfirm --needed \
        base-devel cmake ninja qt6-base qt6-declarative qt6-svg qt6-wayland qt6-webchannel qt6-webengine libsecret openssl \
    && pacman -Scc --noconfirm
