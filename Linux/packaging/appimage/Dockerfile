# The tools that make an AppImage, added to the base image that has the Qt the AppImage
# bundles: packaging/ubuntu-22.04 for x86_64 and packaging/ubuntu-24.04-arm64 for aarch64.
# Each tool is pinned by its checksum.
ARG BASE
FROM ${BASE}

ARG ARCH
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends curl file zsync \
    && rm -rf /var/lib/apt/lists/*

# The AppImages extract themselves rather than mount, since a container has no FUSE.
ENV APPIMAGE_EXTRACT_AND_RUN=1
ENV LANG=C.UTF-8
WORKDIR /opt/appimage-tools
COPY tools.sha256 /opt/appimage-tools/
RUN set -eu; \
    get() { curl -fsSL -o "$1" "$2"; }; \
    get linuxdeploy "https://github.com/linuxdeploy/linuxdeploy/releases/download/1-alpha-20251107-1/linuxdeploy-${ARCH}.AppImage"; \
    get linuxdeploy-plugin-qt "https://github.com/linuxdeploy/linuxdeploy-plugin-qt/releases/download/1-alpha-20250213-1/linuxdeploy-plugin-qt-${ARCH}.AppImage"; \
    get appimagetool "https://github.com/AppImage/appimagetool/releases/download/1.9.1/appimagetool-${ARCH}.AppImage"; \
    get runtime "https://github.com/AppImage/type2-runtime/releases/download/20251108/runtime-${ARCH}"; \
    get ICU-73.LICENSE "https://raw.githubusercontent.com/unicode-org/icu/release-73-2/icu4c/LICENSE"; \
    grep -E " ($ARCH|any) " tools.sha256 | awk '{print $1 "  " $3}' | sha256sum --check --strict; \
    chmod +x linuxdeploy linuxdeploy-plugin-qt appimagetool
# linuxdeploy finds its plugins on the PATH.
ENV PATH=/opt/appimage-tools:$PATH
WORKDIR /
