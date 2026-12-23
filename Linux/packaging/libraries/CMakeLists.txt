# Builds the libraries cmake/Dependencies.cmake pins, for the image the Dockerfile here makes. The
# settings are the app's own (../../CMakeLists.txt), since they're linked into it.
cmake_minimum_required(VERSION 3.28)

project(TrestleLibraries LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)

find_package(Qt6 6.12 REQUIRED COMPONENTS Core Network DBus)
qt_standard_project_setup(REQUIRES 6.12)

include(Dependencies.cmake)
