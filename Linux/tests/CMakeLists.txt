# Each test compiles the app sources it tests, so the tests never start the app itself.
function(trestle_test name)
    cmake_parse_arguments(TEST "" "" "SOURCES;LIBRARIES" ${ARGN})
    qt_add_executable(${name} ${TEST_SOURCES})
    target_include_directories(${name} PRIVATE ${PROJECT_SOURCE_DIR}/src)
    target_compile_definitions(${name} PRIVATE
        TRESTLE_VERSION="${PROJECT_VERSION}"
        FIXTURES="${PROJECT_SOURCE_DIR}/../Protocol/fixtures"
    )
    target_link_libraries(${name} PRIVATE Qt6::Test ${TEST_LIBRARIES})
    trestle_strict(${name})
    add_test(NAME ${name} COMMAND ${name})
    set_tests_properties(${name} PROPERTIES ENVIRONMENT "QT_QPA_PLATFORM=offscreen")
endfunction()

set(APP ${PROJECT_SOURCE_DIR}/src)
set(PROTOCOL_SOURCES
    ${APP}/Protocol/AddressRace.cpp ${APP}/Protocol/DeviceKey.cpp ${APP}/Protocol/Frame.cpp ${APP}/Protocol/JsonReading.cpp
    ${APP}/Protocol/Line.cpp ${APP}/Protocol/MessageTransport.cpp ${APP}/Protocol/PairingCode.cpp ${APP}/Protocol/PinnedKey.cpp
    ${APP}/Protocol/RunnerConnection.cpp ${APP}/Protocol/RunnerDial.cpp ${APP}/Protocol/RunnerNotification.cpp
    ${APP}/Protocol/RunnerSettings.cpp
)
set(PROTOCOL_LIBRARIES Qt6::Core Qt6::Network QCoro6::Core QCoro6::Network OpenSSL::Crypto)
# A runner's link and the row types it holds.
set(RUNNER_LINK_SOURCES
    ${PROTOCOL_SOURCES}
    ${APP}/Pairing/DeviceKeyring.cpp ${APP}/Pairing/DeviceRow.cpp ${APP}/Runners/FailureText.cpp ${APP}/Runners/Login/LineLogin.cpp
    ${APP}/Runners/Login/LineRow.cpp ${APP}/Runners/RunnerLink.cpp ${APP}/Runners/ThisDevice.cpp
)
set(RUNNER_LINK_LIBRARIES ${PROTOCOL_LIBRARIES} Qt6::Qml Qt6::DBus qt6keychain)

trestle_test(ThemeTests
    SOURCES Theme/ThemeTests.cpp
        ${APP}/Theme/Theme.cpp ${APP}/Theme/ThemePalette.cpp ${APP}/Theme/OmarchyThemeWatcher.cpp
        ${APP}/Theme/PortalAppearance.cpp ${APP}/Theme/HyprlandRounding.cpp
    LIBRARIES Qt6::Gui Qt6::Qml Qt6::Network Qt6::DBus
)

trestle_test(ProtocolTests
    SOURCES Protocol/ProtocolTests.cpp Protocol/Fixture.cpp Protocol/Fixture.h Protocol/Signatures.cpp Protocol/Signatures.h
        ${PROTOCOL_SOURCES}
    LIBRARIES ${PROTOCOL_LIBRARIES}
)

trestle_test(PinnedKeyTests
    SOURCES Protocol/PinnedKeyTests.cpp Protocol/LoopbackRunner.cpp Protocol/LoopbackRunner.h
        Protocol/Signatures.cpp Protocol/Signatures.h ${PROTOCOL_SOURCES}
    LIBRARIES ${PROTOCOL_LIBRARIES}
)

trestle_test(RunnerLinkTests
    SOURCES Runners/RunnerLinkTests.cpp Runners/FakeRunner.h ${APP}/Runners/Settings/RunnerSettingsForm.cpp ${RUNNER_LINK_SOURCES}
    LIBRARIES ${RUNNER_LINK_LIBRARIES}
)

trestle_test(LocalRunnerServiceTests
    SOURCES Runners/LocalRunnerServiceTests.cpp ${APP}/Runners/ThisComputer/LocalRunnerService.cpp
    LIBRARIES Qt6::Core Qt6::Qml QCoro6::Core
)

trestle_test(PairingTests
    SOURCES Pairing/PairingTests.cpp Runners/FakeRunner.h
        Protocol/LoopbackRunner.cpp Protocol/LoopbackRunner.h Protocol/Signatures.cpp Protocol/Signatures.h
        ${APP}/Pairing/AccountPassword.cpp ${APP}/Pairing/PresenceKey.cpp ${APP}/Pairing/AddRunnerForm.cpp ${APP}/Pairing/PairDeviceForm.cpp ${APP}/Pairing/QRCode.cpp ${APP}/Runners/RunnersStore.cpp
        ${APP}/Shared/PortalFileChooser.cpp ${RUNNER_LINK_SOURCES}
    LIBRARIES ${RUNNER_LINK_LIBRARIES} Qt6::Gui Qt6::Quick Qt6::Concurrent QCoro6::DBus ZXing::ZXing
)

trestle_test(FirstRunTests
    SOURCES FirstRun/FirstRunTests.cpp ${APP}/FirstRun/FirstRun.cpp
    LIBRARIES Qt6::Core Qt6::Qml
)
