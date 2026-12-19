# The protocol's client.
set(PROTOCOL_SOURCES
    Protocol/AddressRace.cpp Protocol/AddressRace.h
    Protocol/DeviceKey.cpp Protocol/DeviceKey.h
    Protocol/Frame.cpp Protocol/Frame.h
    Protocol/JsonReading.cpp Protocol/JsonReading.h
    Protocol/Line.cpp Protocol/Line.h
    Protocol/MessageTransport.cpp Protocol/MessageTransport.h
    Protocol/Outcome.h
    Protocol/PairingCode.cpp Protocol/PairingCode.h
    Protocol/PinnedKey.cpp Protocol/PinnedKey.h
    Protocol/RunnerConnection.cpp Protocol/RunnerConnection.h
    Protocol/RunnerDial.cpp Protocol/RunnerDial.h
    Protocol/RunnerNotification.cpp Protocol/RunnerNotification.h
    Protocol/RunnerSettings.cpp Protocol/RunnerSettings.h
)

# The runner and CLI are already `trestle`, so the app's binary takes another name.
qt_add_executable(trestle-app
    App/main.cpp
    App/JournalLog.cpp App/JournalLog.h
    ${PROTOCOL_SOURCES}
    Pairing/AccountPassword.cpp Pairing/AccountPassword.h
    Pairing/DeviceKeyring.cpp Pairing/DeviceKeyring.h
    Pairing/PresenceKey.cpp Pairing/PresenceKey.h
    Runners/FailureText.cpp Runners/FailureText.h
    Runners/ThisDevice.cpp Runners/ThisDevice.h
    Shared/PortalFileChooser.cpp Shared/PortalFileChooser.h
)

qt_add_qml_module(trestle-app
    URI Trestle
    QML_FILES
        App/Main.qml
        FirstRun/ClaudeCodeStep.qml
        FirstRun/FirstRunStep.qml
        FirstRun/FirstRunWindow.qml
        Pairing/AddRunnerSheet.qml
        Pairing/DevicesSection.qml
        Pairing/PairDeviceSheet.qml
        Runners/Login/LineLoginSheet.qml
        Runners/Login/LineLoginSteps.qml
        Runners/Login/LinesSection.qml
        Runners/RunnerDetailView.qml
        Runners/RunnerRow.qml
        Runners/RunnerStatusDot.qml
        Runners/RunnersWindow.qml
        Runners/Settings/DateField.qml
        Runners/Settings/RunnerSettingsSection.qml
        Runners/ThisComputer/ThisComputerSection.qml
        Shared/Alert.qml
        Shared/FailureLabel.qml
        Shared/FormSection.qml
        Shared/Sheet.qml
        Shared/TwoLines.qml
    SOURCES
        App/AppSession.cpp App/AppSession.h
        FirstRun/FirstRun.cpp FirstRun/FirstRun.h
        Pairing/AddRunnerForm.cpp Pairing/AddRunnerForm.h
        Pairing/DeviceRow.cpp Pairing/DeviceRow.h
        Pairing/PairDeviceForm.cpp Pairing/PairDeviceForm.h
        Pairing/QRCode.cpp Pairing/QRCode.h
        Runners/Login/LineLogin.cpp Runners/Login/LineLogin.h
        Runners/Login/LineRow.cpp Runners/Login/LineRow.h
        Runners/RunnerLink.cpp Runners/RunnerLink.h
        Runners/RunnersStore.cpp Runners/RunnersStore.h
        Runners/Settings/RunnerSettingsForm.cpp Runners/Settings/RunnerSettingsForm.h
        Runners/ThisComputer/LocalRunnerService.cpp Runners/ThisComputer/LocalRunnerService.h
        Theme/HyprlandRounding.cpp Theme/HyprlandRounding.h
        Theme/OmarchyThemeWatcher.cpp Theme/OmarchyThemeWatcher.h
        Theme/PortalAppearance.cpp Theme/PortalAppearance.h
        Theme/Theme.cpp Theme/Theme.h
        Theme/ThemePalette.cpp Theme/ThemePalette.h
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
# QML type registration includes each QML_ELEMENT's header by its bare name, so every
# folder with one is on the include path.
target_include_directories(trestle-app PRIVATE . App FirstRun Pairing Runners Runners/Login Runners/Settings
    Runners/ThisComputer Theme)
target_link_libraries(trestle-app PRIVATE
    Qt6::Core Qt6::Gui Qt6::Qml Qt6::Quick Qt6::QuickControls2 Qt6::Network Qt6::DBus Qt6::Svg Qt6::Concurrent
    QCoro6::Core QCoro6::Network QCoro6::DBus qt6keychain ZXing::ZXing OpenSSL::Crypto
)
trestle_strict(trestle-app)

include(GNUInstallDirs)
install(TARGETS trestle-app RUNTIME DESTINATION ${CMAKE_INSTALL_BINDIR})
install(FILES ../packaging/trestle.desktop
    DESTINATION ${CMAKE_INSTALL_DATADIR}/applications)
install(FILES ../packaging/trestle.svg
    DESTINATION ${CMAKE_INSTALL_DATADIR}/icons/hicolor/scalable/apps)
