# The oldest system the AppImage runs on (glibc 2.35, GCC 11), with Qt's own
# open-source binaries for the Qt the AppImage bundles. Building here catches
# C++ that GCC 11 can't compile the day it's written.
FROM ubuntu:22.04

ARG QT_VERSION=6.12.1

ENV DEBIAN_FRONTEND=noninteractive
# The libasound2 line is the system libraries Qt's WebEngine build links.
RUN apt-get update && apt-get install -y --no-install-recommends \
        build-essential ca-certificates git ninja-build pkg-config python3-pip \
        libdbus-1-dev libegl1-mesa-dev libfontconfig1-dev libfreetype6-dev libgl1-mesa-dev \
        libglib2.0-dev libsecret-1-dev libssl-dev libvulkan-dev libwayland-dev libx11-xcb-dev \
        libxcb-cursor0 libxcb-icccm4 libxcb-image0 libxcb-keysyms1 libxcb-randr0 \
        libxcb-render-util0 libxcb-shape0 libxcb-xinerama0 libxcb-xkb1 libxkbcommon-dev \
        libxkbcommon-x11-0 \
        libasound2 libnspr4 libnss3 libxcomposite1 libxdamage1 libxkbfile1 libxrandr2 libxtst6 \
    && rm -rf /var/lib/apt/lists/*

# Ubuntu 22.04's CMake (3.22) is older than Qt 6.12 asks for.
RUN pip3 install --no-cache-dir "cmake==4.1.*" "aqtinstall==3.3.*"

# Qt Qml's asset downloader plugin needs Task Tree, which Qt ships as an add-on.
# WebChannel is WebEngine's bridge, and Positioning and SerialPort are what its plugins link.
RUN aqt install-qt linux desktop "$QT_VERSION" linux_gcc_64 --outputdir /opt/qt \
    --modules qttasktree qtwebchannel qtpositioning qtserialport
ENV CMAKE_PREFIX_PATH=/opt/qt/$QT_VERSION/gcc_64

# WebEngine has its own version and sits in Qt's extensions repository, which aqt can't install from.
# The archive's paths are relative to the Qt prefix.
ARG WEBENGINE_BUILD=6.12.1-0-202612090532
ARG WEBENGINE_SHA256=0e9981edd191e58285e050f82e38ed781f3e2bc3405891899b4ea536e31e31df
ADD --checksum=sha256:$WEBENGINE_SHA256 \
    https://download.qt.io/online/qtsdkrepository/linux_x64/extensions/qtwebengine/6121/61401/x86_64/extensions.qtwebengine.6121.61401.linux_gcc_64/${WEBENGINE_BUILD}qtwebengine-Linux-RHEL_9_6-GCC-Linux-RHEL_9_6-X86_64.7z \
    /tmp/webengine.7z
RUN python3 -c "import py7zr; py7zr.SevenZipFile('/tmp/webengine.7z').extractall('/opt/qt/$QT_VERSION/gcc_64')" \
    && rm /tmp/webengine.7z

# Go for the trestle binary, at Runner/go.mod's version, after Qt so changing it keeps Qt's layer.
ARG GO_VERSION=1.27.5
ARG GO_SHA256=174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91
ADD --checksum=sha256:$GO_SHA256 https://go.dev/dl/go$GO_VERSION.linux-amd64.tar.gz /tmp/go.tar.gz
RUN tar -xzf /tmp/go.tar.gz -C /usr/local && rm /tmp/go.tar.gz
ENV PATH=/usr/local/go/bin:$PATH GOTOOLCHAIN=local
