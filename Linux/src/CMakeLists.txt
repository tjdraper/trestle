# The protocol's client.
set(PROTOCOL_SOURCES
    Protocol/AddressRace.cpp Protocol/AddressRace.h
    Protocol/AttachmentUpload.cpp Protocol/AttachmentUpload.h
    Protocol/DeviceKey.cpp Protocol/DeviceKey.h
    Protocol/DeviceNotifications.cpp Protocol/DeviceNotifications.h
    Protocol/FileReading.cpp Protocol/FileReading.h
    Protocol/Frame.cpp Protocol/Frame.h
    Protocol/JsonReading.cpp Protocol/JsonReading.h
    Protocol/Line.cpp Protocol/Line.h
    Protocol/MessageTransport.cpp Protocol/MessageTransport.h
    Protocol/Outcome.h
    Protocol/PairingCode.cpp Protocol/PairingCode.h
    Protocol/PersonRequests.cpp Protocol/PersonRequests.h
    Protocol/PinnedKey.cpp Protocol/PinnedKey.h
    Protocol/RunnerConnection.cpp Protocol/RunnerConnection.h
    Protocol/RunnerDial.cpp Protocol/RunnerDial.h
    Protocol/RunnerNotification.cpp Protocol/RunnerNotification.h
    Protocol/RunnerSettings.cpp Protocol/RunnerSettings.h
    Protocol/RunnerStatus.cpp Protocol/RunnerStatus.h
    Protocol/SessionFollowing.cpp Protocol/SessionFollowing.h
    Protocol/SessionInfo.cpp Protocol/SessionInfo.h
    Protocol/SessionLink.cpp Protocol/SessionLink.h
    Protocol/SessionOptions.cpp Protocol/SessionOptions.h
    Protocol/SessionSummary.cpp Protocol/SessionSummary.h
)

# The runner and CLI are already `trestle`, so the app's binary takes another name.
qt_add_executable(trestle-app
    App/main.cpp
    App/JournalLog.cpp App/JournalLog.h
    App/RunningCopy.cpp App/RunningCopy.h
    ${PROTOCOL_SOURCES}
    CommandPalette/CommandPaletteSearch.cpp CommandPalette/CommandPaletteSearch.h
    CommandPalette/FuzzyMatcher.cpp CommandPalette/FuzzyMatcher.h
    CommandPalette/SearchPickHistory.cpp CommandPalette/SearchPickHistory.h
    Composer/MarkdownFence.cpp Composer/MarkdownFence.h
    Composer/MarkdownFormatting.cpp Composer/MarkdownFormatting.h
    Composer/MarkdownHighlighter.cpp Composer/MarkdownHighlighter.h
    Composer/MarkdownQuote.cpp Composer/MarkdownQuote.h
    Composer/SmartPunctuation.cpp Composer/SmartPunctuation.h
    Dashboard/DashboardSearch.cpp Dashboard/DashboardSearch.h
    Dashboard/DashboardSelection.cpp Dashboard/DashboardSelection.h
    Dashboard/DayRange.cpp Dashboard/DayRange.h
    Dashboard/RunnerSessions.cpp Dashboard/RunnerSessions.h
    Dashboard/SessionOrganizer.cpp Dashboard/SessionOrganizer.h
    Dashboard/SidebarPlace.h
    Launcher/DesktopEntry.cpp Launcher/DesktopEntry.h
    NewSession/DraftPlace.h
    NewSession/TypedPath.cpp NewSession/TypedPath.h
    Pairing/AccountPassword.cpp Pairing/AccountPassword.h
    Pairing/DeviceKeyring.cpp Pairing/DeviceKeyring.h
    Pairing/PresenceKey.cpp Pairing/PresenceKey.h
    Runners/FailureText.cpp Runners/FailureText.h
    Runners/ThisComputer/RunnerFiles.cpp Runners/ThisComputer/RunnerFiles.h
    Runners/ThisDevice.cpp Runners/ThisDevice.h
    Session/Files/ShowInFiles.cpp Session/Files/ShowInFiles.h
    Session/SessionContext.h
    Session/SessionItem.cpp Session/SessionItem.h
    Session/SessionReference.h
    Session/SessionSending.cpp Session/SessionSending.h
    Session/Transcript/SessionPieceLoader.cpp Session/Transcript/SessionPieceLoader.h
    Session/Transcript/SessionTranscript.cpp Session/Transcript/SessionTranscript.h
    Session/Transcript/TranscriptAppearance.cpp Session/Transcript/TranscriptAppearance.h
    Session/Transcript/TranscriptImages.cpp Session/Transcript/TranscriptImages.h
    Session/Transcript/TranscriptUpdates.cpp Session/Transcript/TranscriptUpdates.h
    SessionLinks/LinkedSessionCards.cpp SessionLinks/LinkedSessionCards.h
    SessionLinks/SessionLinkTarget.cpp SessionLinks/SessionLinkTarget.h
    Shared/JsonFile.cpp Shared/JsonFile.h
    Shared/PortalFileChooser.cpp Shared/PortalFileChooser.h
    Tabs/OpenWindows.cpp Tabs/OpenWindows.h
    Updates/Appcast.cpp Updates/Appcast.h
    Updates/UpdateSignature.cpp Updates/UpdateSignature.h
)

# A transcript's page waits, loaded, for the next tab, so there's one of these for the app.
set_source_files_properties(Session/Transcript/SessionWidths.qml Session/Transcript/TranscriptPages.qml PROPERTIES QT_QML_SINGLETON_TYPE TRUE)

qt_add_qml_module(trestle-app
    URI Trestle
    QML_FILES
        App/AppActions.qml
        App/AppMenuBar.qml
        App/Main.qml
        CommandPalette/CommandPaletteView.qml
        Composer/AttachmentChips.qml
        Composer/CompletionList.qml
        Composer/ComposerView.qml
        Composer/ContextRing.qml
        Composer/FileDropOverlay.qml
        Composer/FormattingBar.qml
        Composer/OptionMenuButton.qml
        Composer/PromptEditor.qml
        Composer/SendButton.qml
        Composer/SessionPlace.qml
        Dashboard/ChooseDaysSheet.qml
        Dashboard/DashboardSidebarView.qml
        Dashboard/DashboardView.qml
        Dashboard/FilterButton.qml
        Dashboard/InlineNameField.qml
        Dashboard/SessionListView.qml
        Dashboard/SessionMenu.qml
        Dashboard/SessionRowView.qml
        Dashboard/SidebarRowView.qml
        FirstRun/ClaudeCodeStep.qml
        FirstRun/FirstRunStep.qml
        FirstRun/FirstRunWindow.qml
        NewSession/ChoiceListView.qml
        NewSession/ChoiceRow.qml
        NewSession/ChoiceSection.qml
        NewSession/DraftView.qml
        NewSession/FolderBrowserView.qml
        NewSession/FolderChoices.qml
        NewSession/PlaceChooser.qml
        Notices/NoticeCard.qml
        Notices/NoticesButton.qml
        Notices/NoticesPanel.qml
        Notifications/NotificationSettingsView.qml
        Notifications/PushKeySection.qml
        Pairing/AddRunnerSheet.qml
        Pairing/DevicesSection.qml
        Pairing/PairDeviceSheet.qml
        QuickLook/QuickLookWindow.qml
        Runners/LineForms/LineFormsSection.qml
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
        Session/Bar/FormRequestView.qml
        Session/Bar/PermissionRequestView.qml
        Session/Bar/QuestionCard.qml
        Session/Bar/QuestionCards.qml
        Session/Bar/SessionBarView.qml
        Session/Files/FileDownloadsBar.qml
        Session/Files/FileMenu.qml
        Session/SessionColumn.qml
        Session/SessionSettingsView.qml
        Session/SessionStatusIcon.qml
        Session/SessionView.qml
        Session/Transcript/SessionWidths.qml
        Session/Transcript/TextSizeControl.qml
        Session/Transcript/TranscriptPage.qml
        Session/Transcript/TranscriptPages.qml
        Session/Transcript/TranscriptSandboxSheet.qml
        Session/Transcript/TranscriptView.qml
        Session/Transcript/UnpaintedEdges.qml
        Session/Transcript/WidthIcon.qml
        Session/Transcript/WidthMenuButton.qml
        Session/Transcript/WidthPills.qml
        Session/WorkingLine.qml
        Shared/Alert.qml
        Shared/ButtonMenu.qml
        Shared/CommandItem.qml
        Shared/FailureLabel.qml
        Shared/FittedMenu.qml
        Shared/FormSection.qml
        Shared/Sheet.qml
        Shared/SymbolIcon.qml
        Shared/SymbolButton.qml
        Shared/TwoLines.qml
        Tabs/SessionTabBar.qml
        Tabs/TabWindow.qml
        Updates/UpdateSheet.qml
    SOURCES
        App/AppSession.cpp App/AppSession.h
        CommandPalette/CommandPalette.cpp CommandPalette/CommandPalette.h
        Composer/Composer.cpp Composer/Composer.h
        Composer/ContextFullness.cpp Composer/ContextFullness.h
        Composer/PromptAttachment.cpp Composer/PromptAttachment.h
        Composer/PromptCompleter.cpp Composer/PromptCompleter.h
        Composer/PromptCompletion.cpp Composer/PromptCompletion.h
        Composer/PromptDocument.cpp Composer/PromptDocument.h
        Composer/SessionPickers.cpp Composer/SessionPickers.h
        Dashboard/DashboardFilters.cpp Dashboard/DashboardFilters.h
        Dashboard/DashboardModel.cpp Dashboard/DashboardModel.h
        Dashboard/DashboardSidebar.cpp Dashboard/DashboardSidebar.h
        Dashboard/SessionCommands.cpp Dashboard/SessionCommands.h
        Dashboard/SessionRow.cpp Dashboard/SessionRow.h
        Dashboard/SidebarRow.h
        FirstRun/FirstRun.cpp FirstRun/FirstRun.h
        Launcher/LauncherEntry.cpp Launcher/LauncherEntry.h
        NewSession/Choice.cpp NewSession/Choice.h
        NewSession/ChoiceList.cpp NewSession/ChoiceList.h
        NewSession/FolderBrowser.cpp NewSession/FolderBrowser.h
        NewSession/SessionDraft.cpp NewSession/SessionDraft.h
        Notices/AppNotices.cpp Notices/AppNotices.h
        Notices/Notice.cpp Notices/Notice.h
        Notices/NoticesStore.cpp Notices/NoticesStore.h
        Notices/RunnerNotices.cpp Notices/RunnerNotices.h
        Notifications/ComputerUse.cpp Notifications/ComputerUse.h
        Notifications/DesktopNotifications.cpp Notifications/DesktopNotifications.h
        Notifications/PushHolding.cpp Notifications/PushHolding.h
        Notifications/PushKeyForm.cpp Notifications/PushKeyForm.h
        Notifications/RunnerNotifications.cpp Notifications/RunnerNotifications.h
        Notifications/SessionAlerts.cpp Notifications/SessionAlerts.h
        Pairing/AddRunnerForm.cpp Pairing/AddRunnerForm.h
        Pairing/DeviceRow.cpp Pairing/DeviceRow.h
        Pairing/PairDeviceForm.cpp Pairing/PairDeviceForm.h
        Pairing/QRCode.cpp Pairing/QRCode.h
        QuickLook/QuickLook.cpp QuickLook/QuickLook.h
        Runners/LineForms/LineForms.cpp Runners/LineForms/LineForms.h
        Runners/Login/LineLogin.cpp Runners/Login/LineLogin.h
        Runners/Login/LineRow.cpp Runners/Login/LineRow.h
        Runners/RunnerLink.cpp Runners/RunnerLink.h
        Runners/RunnersStore.cpp Runners/RunnersStore.h
        Runners/Settings/RunnerSettingsForm.cpp Runners/Settings/RunnerSettingsForm.h
        Runners/ThisComputer/LocalRunnerService.cpp Runners/ThisComputer/LocalRunnerService.h
        Runners/ThisComputer/RunnerLeftBehind.cpp Runners/ThisComputer/RunnerLeftBehind.h
        Session/Bar/FormAnswers.cpp Session/Bar/FormAnswers.h
        Session/Bar/FormQuestion.cpp Session/Bar/FormQuestion.h
        Session/Bar/SessionBar.cpp Session/Bar/SessionBar.h
        Session/Files/FileDownloads.cpp Session/Files/FileDownloads.h
        Session/Files/SessionFiles.cpp Session/Files/SessionFiles.h
        Session/SessionFollower.cpp Session/SessionFollower.h
        Session/SessionSettings.cpp Session/SessionSettings.h
        Session/SessionStatus.cpp Session/SessionStatus.h
        Session/Transcript/PagePictureKeeper.cpp Session/Transcript/PagePictureKeeper.h
        Session/Transcript/TranscriptBridge.cpp Session/Transcript/TranscriptBridge.h
        Session/Transcript/TranscriptSandbox.cpp Session/Transcript/TranscriptSandbox.h
        Session/Transcript/TranscriptPort.h
        Session/Transcript/TranscriptSource.cpp Session/Transcript/TranscriptSource.h
        Session/Transcript/WholePixels.cpp Session/Transcript/WholePixels.h
        Updates/AppUpdater.cpp Updates/AppUpdater.h
        Updates/ReleaseNotes.cpp Updates/ReleaseNotes.h
        Shared/KeyedRows.cpp Shared/KeyedRows.h
        Tabs/SessionTab.cpp Tabs/SessionTab.h
        Tabs/SessionTabs.cpp Tabs/SessionTabs.h
        Tabs/WindowTabs.cpp Tabs/WindowTabs.h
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

# The transcript's bundle (Transcript/), which `bin/build` builds first.
qt_add_resources(trestle-app transcript
    PREFIX /transcript
    BASE ${TRESTLE_TRANSCRIPT}
    FILES ${TRESTLE_TRANSCRIPT}/index.html ${TRESTLE_TRANSCRIPT}/transcript.css ${TRESTLE_TRANSCRIPT}/transcript.js
        ${TRESTLE_TRANSCRIPT}/quickLook.html ${TRESTLE_TRANSCRIPT}/quickLook.css ${TRESTLE_TRANSCRIPT}/quickLook.js
)

# QML compiled to C++ calls Qt's private API, which can change in any Qt minor. The
# Arch package runs on the system's Qt, which can move a minor before the package
# is rebuilt, so QML is compiled to bytecode only, which Qt checks at load and
# recompiles from source if it doesn't match.
set_target_properties(trestle-app PROPERTIES QT_QMLCACHEGEN_ARGUMENTS "--only-bytecode")

target_compile_definitions(trestle-app PRIVATE TRESTLE_VERSION="${PROJECT_VERSION}"
    TRESTLE_UPDATES_FEED="${TRESTLE_UPDATES_FEED}" TRESTLE_UPDATES_KEY="${TRESTLE_UPDATES_KEY}")
# QML type registration includes each QML_ELEMENT's header by its bare name, so every
# folder with one is on the include path.
target_include_directories(trestle-app PRIVATE . App CommandPalette Composer Dashboard FirstRun Launcher NewSession Notices Notifications Pairing QuickLook
    Runners Runners/LineForms Runners/Login Runners/Settings Runners/ThisComputer Session Session/Bar Session/Files Session/Transcript Shared Tabs Theme Updates)
target_link_libraries(trestle-app PRIVATE
    Qt6::Core Qt6::Gui Qt6::Qml Qt6::Quick Qt6::QuickControls2 Qt6::Network Qt6::DBus Qt6::Svg Qt6::Concurrent
    Qt6::WebChannel Qt6::WebEngineQuick
    QCoro6::Core QCoro6::Network QCoro6::DBus qt6keychain ZXing::ZXing OpenSSL::Crypto IdleNotify
)
trestle_strict(trestle-app)

include(GNUInstallDirs)
install(TARGETS trestle-app RUNTIME DESTINATION ${CMAKE_INSTALL_BINDIR})
# Quick Look's window has an app ID of its own (QuickLook::bringForward), and this entry gives it the
# app's name and icon, without a second item in the launcher.
install(FILES ../packaging/trestle.desktop ../packaging/trestle-quick-look.desktop
    DESTINATION ${CMAKE_INSTALL_DATADIR}/applications)
install(FILES ../packaging/trestle.svg
    DESTINATION ${CMAKE_INSTALL_DATADIR}/icons/hicolor/scalable/apps)
foreach(size 16x16 24x24 32x32 48x48 64x64 128x128 256x256 512x512)
    install(FILES ../packaging/icons/${size}/trestle.png
        DESTINATION ${CMAKE_INSTALL_DATADIR}/icons/hicolor/${size}/apps)
endforeach()
