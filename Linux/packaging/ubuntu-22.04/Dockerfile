# The oldest system the AppImage runs on (glibc 2.35, GCC 11), with Qt's own
# open-source binaries for the Qt the AppImage bundles. Building here catches
# C++ that GCC 11 can't compile the day it's written.
FROM ubuntu:22.04

ARG QT_VERSION=6.12.1

ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
        build-essential ca-certificates git ninja-build pkg-config python3-pip \
        libdbus-1-dev libegl1-mesa-dev libfontconfig1-dev libfreetype6-dev libgl1-mesa-dev \
        libglib2.0-dev libsecret-1-dev libvulkan-dev libwayland-dev libx11-xcb-dev \
        libxcb-cursor0 libxcb-icccm4 libxcb-image0 libxcb-keysyms1 libxcb-randr0 \
        libxcb-render-util0 libxcb-shape0 libxcb-xinerama0 libxcb-xkb1 libxkbcommon-dev \
        libxkbcommon-x11-0 \
    && rm -rf /var/lib/apt/lists/*

# Ubuntu 22.04's CMake (3.22) is older than Qt 6.12 asks for.
RUN pip3 install --no-cache-dir "cmake==4.1.*" "aqtinstall==3.3.*"

# Qt Qml's asset downloader plugin needs Task Tree, which Qt ships as an add-on.
RUN aqt install-qt linux desktop "$QT_VERSION" linux_gcc_64 --outputdir /opt/qt --modules qttasktree
ENV CMAKE_PREFIX_PATH=/opt/qt/$QT_VERSION/gcc_64
