# The runner and CLI are already `trestle`, so the app's binary takes another name.
qt_add_executable(trestle-app
    App/main.cpp
)

qt_add_qml_module(trestle-app
    URI Trestle
    QML_FILES
        App/Main.qml
)

# The icon and the .desktop file live with the packaging, which installs them; the window
# shows the same icon.
qt_add_resources(trestle-app packaging
    PREFIX /
    BASE ../packaging
    FILES ../packaging/trestle.svg ../packaging/trestle.desktop
)

# QML compiled to C++ calls Qt's private API, which can change in any Qt minor. The
# Arch package runs on the system's Qt, which can move a minor before the package
# is rebuilt, so QML is compiled to bytecode only, which Qt checks at load and
# recompiles from source if it doesn't match.
set_target_properties(trestle-app PROPERTIES QT_QMLCACHEGEN_ARGUMENTS "--only-bytecode")

target_compile_definitions(trestle-app PRIVATE TRESTLE_VERSION="${PROJECT_VERSION}")
target_link_libraries(trestle-app PRIVATE Qt6::Core Qt6::Gui Qt6::Qml Qt6::Quick Qt6::QuickControls2 Qt6::Svg)
trestle_strict(trestle-app)

include(GNUInstallDirs)
install(TARGETS trestle-app RUNTIME DESTINATION ${CMAKE_INSTALL_BINDIR})
install(FILES ../packaging/trestle.desktop
    DESTINATION ${CMAKE_INSTALL_DATADIR}/applications)
install(FILES ../packaging/trestle.svg
    DESTINATION ${CMAKE_INSTALL_DATADIR}/icons/hicolor/scalable/apps)
