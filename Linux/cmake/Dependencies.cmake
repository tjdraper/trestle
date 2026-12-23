# QCoro, qtkeychain, and ZXing are built here from pinned source and linked statically, so
# Clu, the containers, and the release build use the same versions, and a distribution
# moving any of them can't stop the app starting. EXCLUDE_FROM_ALL keeps their headers and
# libraries out of the install tree the packages are made from.
#
# The release's container images hold them already built, by packaging/libraries, from this same
# file, and name the folder in TRESTLE_LIBRARIES.
if(DEFINED ENV{TRESTLE_LIBRARIES})
    list(PREPEND CMAKE_PREFIX_PATH $ENV{TRESTLE_LIBRARIES})
    find_package(QCoro6 REQUIRED COMPONENTS Core Network DBus)
    find_package(Qt6Keychain REQUIRED)
    find_package(ZXing REQUIRED)
    # Installed, ZXing's headers are found only as <ZXing/…>, and from source only without the folder.
    target_include_directories(ZXing::ZXing INTERFACE $ENV{TRESTLE_LIBRARIES}/include/ZXing)
    return()
endif()

include(FetchContent)

set(BUILD_SHARED_LIBS OFF)
set(BUILD_TESTING OFF)

FetchContent_Declare(qcoro
    URL https://github.com/qcoro/qcoro/archive/refs/tags/v0.13.0.tar.gz
    URL_HASH SHA256=4bff7513c5c8e301b66308df05795043b1792ed16381a484e5c990171b8ff19e
    SYSTEM
    EXCLUDE_FROM_ALL
)
set(USE_QT_VERSION 6)
set(QCORO_BUILD_EXAMPLES OFF)
set(QCORO_BUILD_TESTING OFF)
set(QCORO_WITH_QTWEBSOCKETS OFF)
set(QCORO_WITH_QTQUICK OFF)
set(QCORO_WITH_QML OFF)
set(QCORO_WITH_QTTEST OFF)

FetchContent_Declare(qtkeychain
    URL https://github.com/frankosterfeld/qtkeychain/archive/refs/tags/0.18.0.tar.gz
    URL_HASH SHA256=837af59f2b950760a73eff81ccae817f7d3051183b447438dc610bb984a41691
    SYSTEM
    EXCLUDE_FROM_ALL
)
set(BUILD_WITH_QT6 ON)
set(BUILD_TRANSLATIONS OFF)
set(BUILD_TEST_APPLICATION OFF)
set(LIBSECRET_SUPPORT ON)

# Draws a pairing code as a QR code and reads one from a picture, as Core Image and Vision do
# on the Mac.
FetchContent_Declare(zxing
    URL https://github.com/zxing-cpp/zxing-cpp/archive/refs/tags/v2.3.0.tar.gz
    URL_HASH SHA256=64e4139103fdbc57752698ee15b5f0b0f7af9a0331ecbdc492047e0772c417ba
    SYSTEM
    EXCLUDE_FROM_ALL
)
set(ZXING_READERS ON)
set(ZXING_WRITERS OLD)
set(ZXING_EXAMPLES OFF)

FetchContent_MakeAvailable(qcoro qtkeychain zxing)
