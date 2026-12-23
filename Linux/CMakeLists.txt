cmake_minimum_required(VERSION 3.28)

project(Trestle VERSION 0.1.0 LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)
set(CMAKE_EXPORT_COMPILE_COMMANDS ON)

if(NOT CMAKE_BUILD_TYPE)
    set(CMAKE_BUILD_TYPE Debug)
endif()

# The oldest Qt the code supports is the one the Ubuntu 22.04 container builds with.
find_package(Qt6 6.12 REQUIRED COMPONENTS Core Gui Qml Quick QuickControls2 Network DBus Svg Concurrent Test WebChannel WebEngineQuick)
find_package(OpenSSL 3.0 REQUIRED COMPONENTS Crypto)
qt_standard_project_setup(REQUIRES 6.12)

option(TRESTLE_CLANG_TIDY "Run clang-tidy on the app's own sources as they compile" ON)
find_program(TRESTLE_CLANG_TIDY_EXECUTABLE clang-tidy)

# Applied to the app's own targets only, so third-party code builds with its own flags.
function(trestle_strict target)
    target_compile_options(${target} PRIVATE -Wall -Wextra -Wpedantic -Werror)
    if(TRESTLE_CLANG_TIDY AND TRESTLE_CLANG_TIDY_EXECUTABLE)
        set_target_properties(${target} PROPERTIES CXX_CLANG_TIDY "${TRESTLE_CLANG_TIDY_EXECUTABLE};--quiet")
    endif()
endfunction()

# An AppImage release sets both, from the release's gitignored config, so a copy someone else
# builds never updates to one signed with our key. Left empty, the app never updates itself.
set(TRESTLE_UPDATES_FEED "" CACHE STRING "The AppImage's update feed, an https:// URL")
set(TRESTLE_UPDATES_KEY "" CACHE STRING "The update key's public half, in base64, as Sparkle prints it")

include(cmake/Dependencies.cmake)

# A copy `bin/build` refreshes only when the bundle changed, so the app isn't linked again for nothing.
set(TRESTLE_TRANSCRIPT ${CMAKE_CURRENT_SOURCE_DIR}/build/transcript)
if(NOT EXISTS ${TRESTLE_TRANSCRIPT}/transcript.js OR NOT EXISTS ${TRESTLE_TRANSCRIPT}/quickLook.js)
    message(FATAL_ERROR "The transcript isn't built. Build with bin/build, which builds it first.")
endif()

add_subdirectory(src)

# Off in a release's builds, since Scripts/release.sh takes only code that has passed its tests.
option(TRESTLE_TESTS "Build the tests" ON)
if(TRESTLE_TESTS)
    enable_testing()
    add_subdirectory(tests)
endif()
