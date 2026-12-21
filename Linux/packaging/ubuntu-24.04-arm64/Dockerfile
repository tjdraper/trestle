# The arm64 AppImage's build system. Qt's arm64 WebEngine is built on Ubuntu 24.04 and needs
# glibc 2.38, so it can't run on 22.04, which the x86_64 image uses. Qt's own binaries for
# Qt 6.12.1, as that image has. Run it on an arm64 Docker, such as Ivy's OrbStack.
FROM ubuntu:24.04

ARG QT_VERSION=6.12.1

ENV DEBIAN_FRONTEND=noninteractive
# The last two lines are the system libraries Qt's WebEngine and xcb plugin link.
RUN apt-get update && apt-get install -y --no-install-recommends \
        build-essential ca-certificates git ninja-build pkg-config python3-pip \
        libdbus-1-dev libegl1-mesa-dev libfontconfig1-dev libfreetype6-dev libgl1-mesa-dev \
        libglib2.0-dev libsecret-1-dev libssl-dev libvulkan-dev libwayland-dev libx11-xcb-dev \
        libxcb-cursor0 libxcb-icccm4 libxcb-image0 libxcb-keysyms1 libxcb-randr0 \
        libxcb-render-util0 libxcb-shape0 libxcb-xinerama0 libxcb-xkb1 libxkbcommon-dev \
        libxkbcommon-x11-0 \
        libasound2t64 libnspr4 libnss3 libxcomposite1 libxdamage1 libxfixes3 libxkbfile1 libxrandr2 libxtst6 \
        libopus0 libwebp7 libwebpdemux2 libwebpmux3 liblcms2-2 libminizip1t64 libsnappy1v5 libsm6 \
    && rm -rf /var/lib/apt/lists/*

# Ubuntu 24.04's CMake (3.28) is older than Qt 6.12 asks for.
RUN pip3 install --break-system-packages --no-cache-dir "cmake==4.1.*" "aqtinstall==3.3.*"

# Qt Qml's asset downloader plugin needs Task Tree, which Qt ships as an add-on.
# WebChannel is WebEngine's bridge, and Positioning and SerialPort are what its plugins link.
RUN aqt install-qt linux_arm64 desktop "$QT_VERSION" linux_gcc_arm64 --outputdir /opt/qt \
    --modules qttasktree qtwebchannel qtpositioning qtserialport
ENV CMAKE_PREFIX_PATH=/opt/qt/$QT_VERSION/gcc_arm64

# WebEngine has its own version and sits in Qt's extensions repository, which aqt can't install from.
# The archive's paths are relative to the Qt prefix.
ARG WEBENGINE_BUILD=6.12.1-0-202612090532
ARG WEBENGINE_SHA256=f63dd78cf1bb18555bdfee99d82573582dcf5fbacdc265e24e8ee91c22ff1656
ADD --checksum=sha256:$WEBENGINE_SHA256 \
    https://download.qt.io/online/qtsdkrepository/linux_arm64/extensions/qtwebengine/6121/61401/arm64/extensions.qtwebengine.6121.61401.linux_gcc_arm64/${WEBENGINE_BUILD}qtwebengine-Linux-Ubuntu_24_04-GCC-Linux-Ubuntu_24_04-AARCH64.7z \
    /tmp/webengine.7z
RUN python3 -c "import py7zr; py7zr.SevenZipFile('/tmp/webengine.7z').extractall('/opt/qt/$QT_VERSION/gcc_arm64')" \
    && rm /tmp/webengine.7z
