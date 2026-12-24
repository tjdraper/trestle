# Each test compiles the app sources it tests, so the tests never start the app itself.
function(trestle_test name)
    cmake_parse_arguments(TEST "" "" "SOURCES;LIBRARIES" ${ARGN})
    qt_add_executable(${name} ${TEST_SOURCES})
    target_include_directories(${name} PRIVATE ${PROJECT_SOURCE_DIR}/src)
    target_compile_definitions(${name} PRIVATE
        TRESTLE_VERSION="${PROJECT_VERSION}"
        TRESTLE_UPDATES_FEED=""
        TRESTLE_UPDATES_KEY=""
        FIXTURES="${PROJECT_SOURCE_DIR}/../Protocol/fixtures"
    )
    target_link_libraries(${name} PRIVATE Qt6::Test ${TEST_LIBRARIES})
    trestle_strict(${name})
    add_test(NAME ${name} COMMAND ${name})
    set_tests_properties(${name} PROPERTIES ENVIRONMENT "QT_QPA_PLATFORM=offscreen")
endfunction()

set(APP ${PROJECT_SOURCE_DIR}/src)
set(PROTOCOL_SOURCES
    ${APP}/Protocol/AddressRace.cpp ${APP}/Protocol/AttachmentUpload.cpp ${APP}/Protocol/DeviceKey.cpp ${APP}/Protocol/DeviceNotifications.cpp ${APP}/Protocol/FileReading.cpp ${APP}/Protocol/Frame.cpp ${APP}/Protocol/JsonReading.cpp
    ${APP}/Protocol/Line.cpp ${APP}/Protocol/MessageTransport.cpp ${APP}/Protocol/PairingCode.cpp ${APP}/Protocol/PersonRequests.cpp ${APP}/Protocol/PinnedKey.cpp
    ${APP}/Protocol/RunnerConnection.cpp ${APP}/Protocol/RunnerDial.cpp ${APP}/Protocol/RunnerNotification.cpp
    ${APP}/Protocol/RunnerSettings.cpp ${APP}/Protocol/RunnerStatus.cpp ${APP}/Protocol/SessionFollowing.cpp ${APP}/Protocol/SessionInfo.cpp
    ${APP}/Protocol/SessionLink.cpp ${APP}/Protocol/SessionOptions.cpp ${APP}/Protocol/SessionSummary.cpp
)
set(PROTOCOL_LIBRARIES Qt6::Core Qt6::Network QCoro6::Core QCoro6::Network OpenSSL::Crypto)
# A runner's link and the row types it holds.
set(RUNNER_LINK_SOURCES
    ${PROTOCOL_SOURCES}
    ${APP}/Dashboard/RunnerSessions.cpp ${APP}/Notifications/RunnerNotifications.cpp ${APP}/Pairing/DeviceKeyring.cpp ${APP}/Pairing/DeviceRow.cpp
    ${APP}/Runners/FailureText.cpp ${APP}/Runners/LineForms/LineForms.cpp ${APP}/Runners/Login/LineLogin.cpp ${APP}/Runners/Login/LineRow.cpp
    ${APP}/Runners/RunnerLink.cpp ${APP}/Runners/ThisDevice.cpp ${APP}/Session/Bar/FormAnswers.cpp ${APP}/Session/Bar/FormQuestion.cpp
)
# Every runner the app uses, and the sessions on them.
set(SESSION_SOURCES
    ${RUNNER_LINK_SOURCES}
    ${APP}/Pairing/AccountPassword.cpp ${APP}/Pairing/PresenceKey.cpp ${APP}/Runners/RunnersStore.cpp
    ${APP}/Session/SessionItem.cpp ${APP}/Session/SessionStatus.cpp
)
set(RUNNER_LINK_LIBRARIES ${PROTOCOL_LIBRARIES} Qt6::Gui Qt6::Qml Qt6::DBus qt6keychain)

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
    SOURCES Runners/LocalRunnerServiceTests.cpp ${APP}/Runners/ThisComputer/LocalRunnerService.cpp ${APP}/Runners/ThisComputer/RunnerFiles.cpp
    LIBRARIES Qt6::Core Qt6::Qml Qt6::Concurrent QCoro6::Core
)

trestle_test(UpdatesTests
    SOURCES Updates/UpdatesTests.cpp ${APP}/Updates/Appcast.cpp ${APP}/Updates/ReleaseNotes.cpp ${APP}/Updates/ReleaseNotes.h
        ${APP}/Updates/UpdateSignature.cpp ${APP}/Runners/ThisComputer/RunnerFiles.cpp
    LIBRARIES Qt6::Core Qt6::Gui Qt6::Quick OpenSSL::Crypto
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

trestle_test(DashboardTests
    SOURCES Dashboard/DashboardTests.cpp Runners/EmptyKeyring.h Runners/FakeRunner.h ${SESSION_SOURCES}
        ${APP}/Dashboard/DashboardFilters.cpp ${APP}/Dashboard/DashboardModel.cpp ${APP}/Dashboard/DashboardSearch.cpp
        ${APP}/Dashboard/DashboardSelection.cpp ${APP}/Dashboard/DashboardSidebar.cpp ${APP}/Dashboard/DayRange.cpp
        ${APP}/Shared/KeyedRows.cpp ${APP}/Dashboard/SessionCommands.cpp ${APP}/Dashboard/SessionOrganizer.cpp
        ${APP}/Dashboard/SessionRow.cpp ${APP}/Dashboard/SidebarRow.h
    LIBRARIES ${RUNNER_LINK_LIBRARIES} Qt6::Concurrent
)

set(PALETTE_SOURCES
    ${APP}/CommandPalette/CommandPaletteSearch.cpp ${APP}/CommandPalette/FuzzyMatcher.cpp
    ${APP}/CommandPalette/SearchPickHistory.cpp ${APP}/Shared/JsonFile.cpp
)

# A session's tab without its views. A library, since several tests need all of it and clang-tidy checks
# each file as it compiles.
qt_add_library(SessionTabSources STATIC ${SESSION_SOURCES}
    ${APP}/Composer/Composer.cpp ${APP}/Composer/ContextFullness.cpp ${APP}/Composer/MarkdownFence.cpp
    ${APP}/Composer/MarkdownFormatting.cpp ${APP}/Composer/MarkdownHighlighter.cpp ${APP}/Composer/MarkdownQuote.cpp
    ${APP}/Composer/PromptAttachment.cpp ${APP}/QuickLook/QuickLook.cpp
    ${APP}/Composer/PromptCompleter.cpp ${APP}/Composer/PromptCompletion.cpp ${APP}/Composer/PromptDocument.cpp
    ${APP}/Composer/SessionPickers.cpp ${APP}/Composer/SmartPunctuation.cpp
    ${APP}/NewSession/Choice.cpp ${APP}/NewSession/SessionDraft.cpp
    ${APP}/Session/Bar/SessionBar.cpp
    ${APP}/Session/Files/FileDownloads.cpp ${APP}/Session/Files/SessionFiles.cpp ${APP}/Session/Files/ShowInFiles.cpp
    ${APP}/Session/SessionFollower.cpp ${APP}/Session/SessionSending.cpp ${APP}/Session/SessionSettings.cpp
    ${APP}/Session/Transcript/SessionPieceLoader.cpp ${APP}/Session/Transcript/SessionTranscript.cpp
    ${APP}/Session/Transcript/TranscriptAppearance.cpp ${APP}/Session/Transcript/TranscriptBridge.cpp
    ${APP}/Session/Transcript/TranscriptImages.cpp ${APP}/Session/Transcript/TranscriptUpdates.cpp
    ${APP}/SessionLinks/LinkedSessionCards.cpp ${APP}/SessionLinks/SessionLinkTarget.cpp ${APP}/Shared/PortalFileChooser.cpp
)
target_include_directories(SessionTabSources PUBLIC ${APP})
target_compile_definitions(SessionTabSources PRIVATE TRESTLE_VERSION="${PROJECT_VERSION}")
target_link_libraries(SessionTabSources PUBLIC ${RUNNER_LINK_LIBRARIES} Qt6::Concurrent Qt6::Gui Qt6::Quick QCoro6::DBus)
trestle_strict(SessionTabSources)

trestle_test(SessionTabsTests
    SOURCES Tabs/SessionTabsTests.cpp Runners/EmptyKeyring.h Runners/FakeRunner.h ${PALETTE_SOURCES}
        ${APP}/CommandPalette/CommandPalette.cpp ${APP}/NewSession/FolderBrowser.cpp ${APP}/NewSession/TypedPath.cpp
        ${APP}/Tabs/OpenWindows.cpp ${APP}/Tabs/SessionTab.cpp ${APP}/Tabs/SessionTabs.cpp ${APP}/Tabs/WindowTabs.cpp
    LIBRARIES SessionTabSources
)

trestle_test(NewSessionTests
    SOURCES NewSession/NewSessionTests.cpp Runners/EmptyKeyring.h Runners/FakeRunner.h
        ${APP}/NewSession/ChoiceList.cpp ${APP}/Shared/KeyedRows.cpp
        ${APP}/Tabs/SessionTab.cpp
    LIBRARIES SessionTabSources
)

trestle_test(SessionTranscriptTests
    SOURCES Session/SessionTranscriptTests.cpp Session/LongSession.h Runners/EmptyKeyring.h Runners/FakeRunner.h
    LIBRARIES SessionTabSources
)

trestle_test(SessionFilesTests
    SOURCES Session/SessionFilesTests.cpp Session/LongSession.h Runners/EmptyKeyring.h Runners/FakeRunner.h
    LIBRARIES SessionTabSources
)

trestle_test(SessionBarTests
    SOURCES Session/SessionBarTests.cpp Session/LongSession.h Runners/EmptyKeyring.h Runners/FakeRunner.h
    LIBRARIES SessionTabSources
)

trestle_test(ComposerTests
    SOURCES Composer/ComposerTests.cpp Session/LongSession.h Runners/EmptyKeyring.h Runners/FakeRunner.h
    LIBRARIES SessionTabSources
)

trestle_test(QuickLookTests
    SOURCES QuickLook/QuickLookTests.cpp
    LIBRARIES SessionTabSources
)

trestle_test(WholePixelsTests
    SOURCES Session/WholePixelsTests.cpp ${APP}/Session/Transcript/WholePixels.cpp ${APP}/Session/Transcript/WholePixels.h
    LIBRARIES Qt6::Quick
)

trestle_test(PagePictureKeeperTests
    SOURCES Session/PagePictureKeeperTests.cpp ${APP}/Session/Transcript/PagePictureKeeper.cpp ${APP}/Session/Transcript/PagePictureKeeper.h
    LIBRARIES Qt6::Quick
)

trestle_test(TranscriptPageTests
    SOURCES Session/TranscriptPageTests.cpp Session/LongSession.h Runners/EmptyKeyring.h Runners/FakeRunner.h
        ${APP}/Session/Transcript/TranscriptPort.h ${APP}/Session/Transcript/TranscriptSource.cpp ${APP}/Session/Transcript/TranscriptSource.h
    LIBRARIES SessionTabSources Qt6::WebChannel Qt6::WebEngineQuick
)
target_compile_definitions(TranscriptPageTests PRIVATE PAGE_FILES="${CMAKE_CURRENT_SOURCE_DIR}/Session")
qt_add_resources(TranscriptPageTests transcript
    PREFIX /transcript
    BASE ${TRESTLE_TRANSCRIPT}
    FILES ${TRESTLE_TRANSCRIPT}/index.html ${TRESTLE_TRANSCRIPT}/transcript.css ${TRESTLE_TRANSCRIPT}/transcript.js
        ${TRESTLE_TRANSCRIPT}/quickLook.html ${TRESTLE_TRANSCRIPT}/quickLook.css ${TRESTLE_TRANSCRIPT}/quickLook.js
)

trestle_test(CommandPaletteTests
    SOURCES CommandPalette/CommandPaletteTests.cpp ${PALETTE_SOURCES}
    LIBRARIES Qt6::Core
)

# A process of its own, as a later launch of the app is.
qt_add_executable(RunningCopyLauncher App/RunningCopyLauncher.cpp ${APP}/App/RunningCopy.cpp)
target_include_directories(RunningCopyLauncher PRIVATE ${APP})
target_link_libraries(RunningCopyLauncher PRIVATE Qt6::Core Qt6::Network)
trestle_strict(RunningCopyLauncher)

trestle_test(RunningCopyTests
    SOURCES App/RunningCopyTests.cpp ${APP}/App/RunningCopy.cpp
    LIBRARIES Qt6::Core Qt6::Network
)
target_compile_definitions(RunningCopyTests PRIVATE LAUNCHER="$<TARGET_FILE:RunningCopyLauncher>")
add_dependencies(RunningCopyTests RunningCopyLauncher)

trestle_test(NotificationsTests
    SOURCES Notifications/NotificationsTests.cpp Runners/EmptyKeyring.h Runners/FakeRunner.h ${SESSION_SOURCES}
        ${APP}/Notifications/PushHolding.cpp ${APP}/Notifications/PushKeyForm.cpp ${APP}/Notifications/SessionAlerts.cpp ${APP}/Shared/PortalFileChooser.cpp
    LIBRARIES ${RUNNER_LINK_LIBRARIES} Qt6::Concurrent QCoro6::DBus
)

trestle_test(LauncherTests
    SOURCES Launcher/LauncherTests.cpp ${APP}/Launcher/DesktopEntry.cpp ${APP}/Launcher/LauncherEntry.cpp
    LIBRARIES Qt6::Core Qt6::Qml
)

trestle_test(NoticesTests
    SOURCES Notices/NoticesTests.cpp Runners/EmptyKeyring.h Runners/FakeRunner.h ${SESSION_SOURCES}
        ${APP}/Launcher/DesktopEntry.cpp ${APP}/Launcher/LauncherEntry.cpp
        ${APP}/Notices/AppNotices.cpp ${APP}/Notices/Notice.cpp ${APP}/Notices/NoticesStore.cpp ${APP}/Notices/RunnerNotices.cpp
        ${APP}/Runners/ThisComputer/LocalRunnerService.cpp ${APP}/Runners/ThisComputer/RunnerLeftBehind.cpp
        ${APP}/Runners/ThisComputer/RunnerFiles.cpp ${APP}/Updates/Appcast.cpp
    LIBRARIES ${RUNNER_LINK_LIBRARIES} Qt6::Concurrent
)

trestle_test(TranscriptSandboxTests
    SOURCES Session/TranscriptSandboxTests.cpp ${APP}/Session/Transcript/TranscriptSandbox.cpp
    LIBRARIES Qt6::Core Qt6::Qml
)
