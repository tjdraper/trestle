pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Templates as T

import Trestle

// A window of tabs: its menu bar, its tab bar, and the selected tab's view. The other tabs' views stay
// as they were behind it.
ApplicationWindow {
    id: tabWindow

    required property AppSession session
    required property WindowTabs tabs
    readonly property string tabFormat: "application/x-trestle-tab"
    // Sheets open in this window, which its commands wait for.
    property int sheetCount: 0

    // Shows a sheet in this window, and takes it away once it's closed.
    function present(component: Component, properties: var) {
        const sheet = component.createObject(contentItem, properties) as T.Popup;
        ++sheetCount;
        sheet.closed.connect(() => {
            --sheetCount;
            sheet.destroy();
        });
        sheet.open();
    }

    width: 1100
    height: 760
    minimumWidth: 640
    minimumHeight: 420
    title: tabs.current?.isDashboard ? qsTr("Trestle") : (tabs.current?.title ?? qsTr("Trestle"))
    color: Theme.content

    // Menus and tooltips take the roles their window doesn't set itself from Qt Quick's light system
    // palette, not from the app's, so they and the menu bar would stay light in a dark theme.
    palette.window: Theme.window
    // Text colors are set a group at a time, since `palette.text` alone would replace the disabled one.
    palette.active.windowText: Theme.text
    palette.inactive.windowText: Theme.text
    palette.disabled.windowText: Theme.tertiaryText
    palette.base: Theme.content
    palette.alternateBase: Theme.fill
    palette.active.text: Theme.text
    palette.inactive.text: Theme.text
    palette.disabled.text: Theme.tertiaryText
    palette.button: Theme.fill
    palette.active.buttonText: Theme.text
    palette.inactive.buttonText: Theme.text
    palette.disabled.buttonText: Theme.tertiaryText
    palette.highlight: Theme.accent
    palette.highlightedText: Theme.accentText
    palette.placeholderText: Theme.tertiaryText
    palette.toolTipBase: Theme.content
    palette.toolTipText: Theme.text

    onWidthChanged: rememberSize()
    onHeightChanged: rememberSize()
    Component.onCompleted: {
        if (tabs.size.width > 0) {
            width = tabs.size.width;
            height = tabs.size.height;
        }
        show();
    }
    onActiveChanged: {
        if (active) {
            session.tabs.windowActivated(tabs);
            session.localRunner.refresh();
            session.launcher.refresh();
            session.dashboard.refresh();
        }
    }
    onClosing: session.tabs.windowClosing(tabs)

    // Before it's shown, its size is still the one it starts at.
    function rememberSize() {
        if (visible) {
            tabs.size = Qt.size(width, height);
        }
    }

    AppActions {
        id: windowActions

        session: tabWindow.session
        tabs: tabWindow.tabs
        isBlocked: tabWindow.sheetCount > 0
        isEditingText: tabWindow.activeFocusItem instanceof TextInput || tabWindow.activeFocusItem instanceof TextEdit
        onPaletteRequested: paletteView.toggle()
        onCloseWindowRequested: tabWindow.close()
        onFullScreenRequested: tabWindow.visibility = tabWindow.visibility === Window.FullScreen ? Window.AutomaticVisibility : Window.FullScreen
        onUpdatesRequested: tabWindow.present(updateSheet, {
            updater: tabWindow.session.updater
        })
        onLauncherRequested: {
            const launcher = tabWindow.session.launcher;
            if (!launcher.isAdded) {
                tabWindow.present(addToLauncher, {});
            } else if (!launcher.remove()) {
                tabWindow.present(launcherFailure, {});
            }
        }
    }

    Component {
        id: addToLauncher

        Alert {
            message: qsTr("Add Trestle to the launcher?")
            informative: qsTr("Trestle’s entry and icon go in your own data folder, and open this AppImage. "
                + "It can then be pinned to a dock too. Remove from Launcher, in the Help menu, takes them out again.")
            confirm: qsTr("Add")
            onConfirmed: {
                if (!tabWindow.session.launcher.add()) {
                    tabWindow.present(launcherFailure, {});
                }
            }
        }
    }

    Component {
        id: launcherFailure

        Alert {
            message: qsTr("The Launcher Didn’t Change")
            informative: tabWindow.session.launcher.failure
            confirm: qsTr("OK")
            canCancel: false
        }
    }

    Component {
        id: updateSheet

        UpdateSheet {}
    }

    Connections {
        target: tabWindow.tabs

        function onForwardRequested(activationToken: string) {
            tabWindow.session.bringForward(tabWindow, activationToken);
        }

        function onCloseRequested() {
            tabWindow.close();
        }
    }

    menuBar: AppMenuBar {
        id: appMenuBar

        actions: windowActions
    }

    header: SessionTabBar {
        id: tabBar

        session: tabWindow.session
        window: tabWindow
        tabs: tabWindow.tabs
        isWindowActive: tabWindow.active
        tabFormat: tabWindow.tabFormat
        dropSlot: tabDrop.containsDrag ? tabBar.slotAt(tabDrop.drag.x) : -1
        onNewTabRequested: windowActions.newSession.trigger()

        DropArea {
            id: tabDrop

            anchors.fill: parent
            keys: [tabWindow.tabFormat]
            onDropped: drop => {
                tabWindow.session.tabs.dropTab(drop.getDataAsString(tabWindow.tabFormat), tabWindow.tabs, tabBar.slotAt(drop.x));
                drop.accept(Qt.MoveAction);
            }
        }
    }

    Component {
        id: refusedLink

        Alert {
            message: qsTr("Can’t Open This Session")
            informative: qsTr("The link is for a runner this computer hasn’t paired with, or one that hasn’t connected.")
            confirm: qsTr("OK")
            canCancel: false
        }
    }

    Connections {
        target: tabWindow.session.tabs

        function onLinkRefused() {
            if (tabWindow.active) {
                tabWindow.present(refusedLink, {});
            }
        }
    }

    CommandPaletteView {
        id: paletteView

        presenter: tabWindow.session.palette
        menuBar: appMenuBar
        top: tabBar.y + tabBar.height
    }

    Repeater {
        model: tabWindow.tabs

        delegate: Loader {
            id: page

            required property SessionTab tab
            readonly property bool isCurrent: tab === tabWindow.tabs.current

            function takeFocus() {
                if (isCurrent && item !== null) {
                    (item as FocusScope).forceActiveFocus();
                }
            }

            anchors.fill: parent
            visible: isCurrent
            sourceComponent: tab.isDashboard ? dashboardView : tab.follower !== null ? sessionView : draftView
            onIsCurrentChanged: takeFocus()
            onLoaded: takeFocus()

            Binding {
                target: page.tab
                property: "isSeen"
                value: tabWindow.active && page.isCurrent
            }

            Component {
                id: dashboardView

                DashboardView {
                    session: tabWindow.session
                    window: tabWindow
                    actions: windowActions
                }
            }

            Component {
                id: sessionView

                SessionView {
                    tab: page.tab
                    session: tabWindow.session
                    window: tabWindow
                }
            }

            Component {
                id: draftView

                DraftView {
                    tab: page.tab
                    session: tabWindow.session
                    window: tabWindow
                }
            }
        }
    }

    // A tab dropped below the tab bar. Over the views, since a transcript's page would take it.
    DropArea {
        anchors.fill: parent
        keys: [tabWindow.tabFormat]
        onDropped: drop => {
            tabWindow.session.tabs.dropTabOnWindow(drop.getDataAsString(tabWindow.tabFormat), tabWindow.tabs);
            drop.accept(Qt.MoveAction);
        }
    }
}
