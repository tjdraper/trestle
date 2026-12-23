import QtQuick
import QtQuick.Controls

import Trestle

// Every command a window has, for its menu bar, its context menus, and the palette, so each is
// titled, enabled, and given its shortcut once. The Mac's ⌘ becomes Ctrl, and ⌥ becomes Alt. The
// session commands are off while a text field has the cursor, where Ctrl+Backspace deletes a word.
Item {
    id: actions

    required property AppSession session
    required property WindowTabs tabs
    // While a sheet asks something, nothing behind it runs.
    required property bool isBlocked
    required property bool isEditingText

    readonly property SessionCommands commands: session.commands
    readonly property DashboardModel dashboard: session.dashboard
    readonly property bool isDashboard: tabs.current?.isDashboard ?? false
    readonly property LauncherEntry launcherEntry: session.launcher
    readonly property SessionSettings sessionSettings: session.sessionSettings
    readonly property TranscriptBridge transcript: tabs.current?.transcript ?? null
    readonly property Composer composer: tabs.current?.composer ?? null
    readonly property string sessionWidth: tabs.sessionWidth || sessionSettings.width
    readonly property bool canScroll: !isBlocked && transcript !== null
    readonly property bool canWiden: !isBlocked && composer !== null
    readonly property bool canAct: !isBlocked && isDashboard && !isEditingText && commands.count > 0

    signal paletteRequested
    signal closeWindowRequested
    signal fullScreenRequested
    signal updatesRequested
    signal launcherRequested

    property alias newSession: newSession
    property alias settings: settings
    property alias checkForUpdates: checkForUpdates
    property alias launcher: launcher
    property alias closeTab: closeTab
    property alias closeWindow: closeWindow
    property alias quit: quit
    property alias search: search
    property alias toggleSidebar: toggleSidebar
    property alias openPalette: openPalette
    property alias fullScreen: fullScreen
    property alias open: open
    property alias rename: rename
    property alias pin: pin
    property alias markRead: markRead
    property alias archive: archive
    property alias copyResume: copyResume
    property alias copyLinks: copyLinks
    property alias deleteSessions: deleteSessions
    property alias favorite: favorite
    property alias stopTurn: stopTurn
    property alias scrollTop: scrollTop
    property alias scrollEnd: scrollEnd
    property alias pageUp: pageUp
    property alias pageDown: pageDown
    property alias bigger: bigger
    property alias smaller: smaller
    property alias actualSize: actualSize
    property alias narrow: narrow
    property alias medium: medium
    property alias wide: wide
    property alias fullWidth: fullWidth
    property alias defaultWidth: defaultWidth
    property alias showDashboard: showDashboard
    property alias welcome: welcome
    property alias nextTab: nextTab
    property alias previousTab: previousTab
    property alias lastTab: lastTab
    property alias moveTab: moveTab
    property alias mergeWindows: mergeWindows

    visible: false

    Action {
        id: newSession

        text: qsTr("New Session")
        shortcut: "Ctrl+N"
        enabled: !actions.isBlocked
        onTriggered: {
            const tab = actions.tabs.current;
            if (actions.isDashboard) {
                actions.session.newSessionFromDashboard();
            } else {
                actions.session.newSessionLike(tab);
            }
        }
    }

    Action {
        id: checkForUpdates

        text: qsTr("Check for Updates…")
        enabled: !actions.isBlocked
        onTriggered: actions.updatesRequested()
    }

    Action {
        id: launcher

        text: actions.launcherEntry.isAdded ? qsTr("Remove from Launcher") : qsTr("Add to Launcher…")
        enabled: !actions.isBlocked && (actions.launcherEntry.canAdd || actions.launcherEntry.isAdded)
        onTriggered: actions.launcherRequested()
    }

    Action {
        id: settings

        text: qsTr("Settings…")
        shortcut: "Ctrl+,"
        enabled: !actions.isBlocked
        onTriggered: actions.session.showSettings()
    }

    Action {
        id: closeTab

        text: qsTr("Close Tab")
        shortcut: "Ctrl+W"
        enabled: !actions.isBlocked
        onTriggered: actions.session.tabs.closeTab(actions.tabs.current)
    }

    Action {
        id: closeWindow

        text: qsTr("Close Window")
        shortcut: "Ctrl+Shift+W"
        enabled: !actions.isBlocked
        onTriggered: actions.closeWindowRequested()
    }

    Action {
        id: quit

        text: qsTr("Quit")
        shortcut: "Ctrl+Q"
        onTriggered: actions.session.tabs.quit()
    }

    Action {
        id: search

        text: qsTr("Search Sessions")
        shortcut: "Ctrl+F"
        enabled: !actions.isBlocked
        onTriggered: {
            actions.session.tabs.showDashboard();
            actions.dashboard.searchFocusRequested();
        }
    }

    Action {
        id: toggleSidebar

        text: actions.dashboard.isSidebarShown ? qsTr("Hide Sidebar") : qsTr("Show Sidebar")
        shortcut: "Ctrl+Alt+S"
        enabled: !actions.isBlocked && actions.isDashboard
        onTriggered: actions.dashboard.isSidebarShown = !actions.dashboard.isSidebarShown
    }

    Action {
        id: openPalette

        text: qsTr("Command Palette…")
        shortcut: "Ctrl+P"
        enabled: !actions.isBlocked
        onTriggered: actions.paletteRequested()
    }

    Action {
        id: fullScreen

        text: qsTr("Full Screen")
        shortcut: "F11"
        onTriggered: actions.fullScreenRequested()
    }

    Action {
        id: open

        text: actions.commands.count > 1 ? qsTr("Open %1 Sessions").arg(actions.commands.count) : qsTr("Open")
        shortcut: "Ctrl+O"
        enabled: actions.canAct
        onTriggered: actions.commands.open()
    }

    Action {
        id: rename

        text: qsTr("Rename")
        shortcut: "Ctrl+Shift+R"
        enabled: actions.canAct && actions.commands.count === 1
        onTriggered: actions.commands.rename()
    }

    Action {
        id: pin

        text: actions.commands.count > 0 && !actions.commands.pins ? qsTr("Unpin") : qsTr("Pin")
        shortcut: "Ctrl+Shift+P"
        enabled: actions.canAct
        onTriggered: actions.commands.pin()
    }

    Action {
        id: markRead

        text: actions.commands.count > 0 && !actions.commands.marksUnread ? qsTr("Mark as Read") : qsTr("Mark as Unread")
        shortcut: "Ctrl+Shift+U"
        enabled: actions.canAct
        onTriggered: actions.commands.markRead()
    }

    Action {
        id: archive

        text: actions.commands.count > 0 && !actions.commands.archives ? qsTr("Unarchive") : qsTr("Archive")
        shortcut: "Ctrl+Shift+A"
        enabled: actions.canAct
        onTriggered: actions.commands.archive()
    }

    Action {
        id: copyResume

        text: actions.commands.count > 1 ? qsTr("Copy Resume Commands") : qsTr("Copy Resume Command")
        shortcut: "Ctrl+Shift+C"
        enabled: actions.canAct && actions.commands.canCopyResume
        onTriggered: actions.commands.copyResume()
    }

    Action {
        id: copyLinks

        text: actions.commands.count > 1 ? qsTr("Copy Links") : qsTr("Copy Link")
        shortcut: "Ctrl+Alt+C"
        enabled: actions.canAct && actions.commands.canCopyLinks
        onTriggered: actions.commands.copyLinks()
    }

    Action {
        id: deleteSessions

        text: actions.commands.count > 1 ? qsTr("Delete %1 Sessions…").arg(actions.commands.count) : qsTr("Delete…")
        shortcut: "Ctrl+Backspace"
        enabled: actions.canAct
        onTriggered: actions.commands.askToDelete()
    }

    Action {
        id: favorite

        text: actions.commands.favorites ? qsTr("Add Project to Favorites") : qsTr("Remove Project from Favorites")
        shortcut: "Ctrl+D"
        enabled: !actions.isBlocked && actions.isDashboard && actions.commands.hasProject
        onTriggered: actions.commands.favorite()
    }

    Action {
        id: stopTurn

        text: qsTr("Stop Turn")
        shortcut: "Ctrl+."
        enabled: !actions.isBlocked && (actions.composer?.isTurnRunning ?? false)
        onTriggered: actions.composer.stopTurn()
    }

    Action {
        id: scrollTop

        text: qsTr("Scroll to Top")
        shortcut: "Ctrl+Up"
        enabled: actions.canScroll
        onTriggered: actions.transcript.scroll("top")
    }

    Action {
        id: scrollEnd

        text: qsTr("Scroll to End")
        shortcut: "Ctrl+Down"
        enabled: actions.canScroll
        onTriggered: actions.transcript.scroll("end")
    }

    Action {
        id: pageUp

        text: qsTr("Page Up")
        shortcut: "PgUp"
        enabled: actions.canScroll
        onTriggered: actions.transcript.scroll("pageUp")
    }

    Action {
        id: pageDown

        text: qsTr("Page Down")
        shortcut: "PgDown"
        enabled: actions.canScroll
        onTriggered: actions.transcript.scroll("pageDown")
    }

    Action {
        id: bigger

        text: qsTr("Bigger")
        shortcut: "Ctrl+="
        enabled: !actions.isBlocked && actions.sessionSettings.textSize < actions.sessionSettings.biggestTextSize
        onTriggered: actions.sessionSettings.textSize += 1
    }

    Action {
        id: smaller

        text: qsTr("Smaller")
        shortcut: "Ctrl+-"
        enabled: !actions.isBlocked && actions.sessionSettings.textSize > actions.sessionSettings.smallestTextSize
        onTriggered: actions.sessionSettings.textSize -= 1
    }

    Action {
        id: actualSize

        text: qsTr("Actual Size")
        shortcut: "Ctrl+Shift+0"
        enabled: !actions.isBlocked && actions.sessionSettings.textSize !== actions.sessionSettings.standardTextSize
        onTriggered: actions.sessionSettings.textSize = actions.sessionSettings.standardTextSize
    }

    Action {
        id: narrow

        text: qsTr("Narrow")
        shortcut: "Ctrl+Alt+1"
        enabled: actions.canWiden && actions.sessionWidth !== "narrow"
        onTriggered: actions.tabs.sessionWidth = "narrow"
    }

    Action {
        id: medium

        text: qsTr("Medium")
        shortcut: "Ctrl+Alt+2"
        enabled: actions.canWiden && actions.sessionWidth !== "medium"
        onTriggered: actions.tabs.sessionWidth = "medium"
    }

    Action {
        id: wide

        text: qsTr("Wide")
        shortcut: "Ctrl+Alt+3"
        enabled: actions.canWiden && actions.sessionWidth !== "wide"
        onTriggered: actions.tabs.sessionWidth = "wide"
    }

    Action {
        id: fullWidth

        text: qsTr("Full Width")
        shortcut: "Ctrl+Alt+4"
        enabled: actions.canWiden && actions.sessionWidth !== "full"
        onTriggered: actions.tabs.sessionWidth = "full"
    }

    Action {
        id: defaultWidth

        text: qsTr("Use Default Width")
        shortcut: "Ctrl+Alt+0"
        enabled: actions.canWiden && actions.tabs.sessionWidth !== ""
        onTriggered: actions.tabs.sessionWidth = ""
    }

    Action {
        id: showDashboard

        text: qsTr("Show Dashboard")
        shortcut: "Ctrl+0"
        enabled: !actions.isBlocked
        onTriggered: actions.session.tabs.showDashboard()
    }

    Action {
        id: welcome

        text: qsTr("Welcome to Trestle")
        enabled: !actions.isBlocked
        onTriggered: actions.session.firstRun.request()
    }

    Action {
        id: nextTab

        text: qsTr("Show Next Tab")
        shortcut: "Ctrl+Tab"
        enabled: !actions.isBlocked && actions.tabs.count > 1
        onTriggered: actions.tabs.selectNext()
    }

    Action {
        id: previousTab

        text: qsTr("Show Previous Tab")
        shortcut: "Ctrl+Shift+Tab"
        enabled: !actions.isBlocked && actions.tabs.count > 1
        onTriggered: actions.tabs.selectPrevious()
    }

    Action {
        id: lastTab

        text: qsTr("Select Last Tab")
        shortcut: "Ctrl+9"
        enabled: !actions.isBlocked && actions.tabs.count > 1
        onTriggered: actions.tabs.select(actions.tabs.count - 1)
    }

    Action {
        id: moveTab

        text: qsTr("Move Tab to New Window")
        enabled: !actions.isBlocked && actions.tabs.count > 1
        onTriggered: actions.session.tabs.moveToNewWindow(actions.tabs.current)
    }

    Action {
        id: mergeWindows

        text: qsTr("Merge All Windows")
        enabled: !actions.isBlocked && actions.session.tabs.windowCount > 1
        onTriggered: actions.session.tabs.mergeAllWindows(actions.tabs)
    }
}
