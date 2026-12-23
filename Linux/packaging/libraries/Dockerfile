# Adds QCoro, qtkeychain, and ZXing, already built, to an image a release builds the app in, so
# each release doesn't compile them again. Scripts/release/linux.sh makes it from this folder and
# cmake/Dependencies.cmake, and names it after what both hold, so a new pin makes a new image.
ARG BASE
FROM ${BASE}

COPY CMakeLists.txt Dependencies.cmake /tmp/libraries/
# Dependencies.cmake leaves the libraries out of the install, for the app's sake, so each one's own
# folder is built and installed by name. The app includes qtkeychain's header by its source folder's
# name, not the one it's installed under.
RUN set -eu; \
    cmake -S /tmp/libraries -B /tmp/libraries/build -G Ninja -DCMAKE_BUILD_TYPE=Release \
        -DCMAKE_INSTALL_PREFIX=/opt/trestle-libraries -DCMAKE_INSTALL_LIBDIR=lib; \
    for library in qcoro qtkeychain zxing; do \
        cmake --build /tmp/libraries/build --target "_deps/$library-build/all"; \
        cmake --install "/tmp/libraries/build/_deps/$library-build"; \
    done; \
    ln -s qt6keychain /opt/trestle-libraries/include/qtkeychain; \
    rm -rf /tmp/libraries
ENV TRESTLE_LIBRARIES=/opt/trestle-libraries
