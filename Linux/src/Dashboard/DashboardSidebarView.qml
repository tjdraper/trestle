pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls

import Trestle

// Favorite projects, what needs you, pins, the archive, and each runner with its projects. Favorites
// are dragged into order within their runner, which keeps it.
Rectangle {
    id: view

    required property AppSession session
    readonly property DashboardSidebar sidebar: session.dashboard.sidebar
    // The row a favorite being dragged is over, and whether it would go above it.
    property int dropIndex: -1
    property bool dropsAbove: false

    color: Theme.window

    ListView {
        id: list

        anchors.fill: parent
        topMargin: 8
        bottomMargin: 8
        clip: true
        boundsBehavior: Flickable.StopAtBounds
        activeFocusOnTab: true
        keyNavigationEnabled: false
        model: view.sidebar.rows
        ScrollBar.vertical: ScrollBar {}
        Accessible.role: Accessible.Tree
        Accessible.name: qsTr("Places")
        Keys.onUpPressed: view.sidebar.move(-1)
        Keys.onDownPressed: view.sidebar.move(1)
        Keys.onLeftPressed: currentLink(false)
        Keys.onRightPressed: currentLink(true)

        function currentLink(expanded: bool) {
            const row = itemAtIndex(view.sidebar.rows.indexOf(view.sidebar.chosenKey)) as SidebarRowView;
            if (row !== null && row.value.isRunner) {
                view.sidebar.setRunnerExpanded(row.value.runnerId, expanded);
            }
        }

        Connections {
            target: view.sidebar

            function onPlaceChanged() {
                list.positionViewAtIndex(view.sidebar.rows.indexOf(view.sidebar.chosenKey), ListView.Contain);
            }
        }

        delegate: SidebarRowView {
            width: list.width
            isChosen: key === view.sidebar.chosenKey
            hasFocus: isChosen && list.activeFocus
            dropEdge: view.dropIndex !== index ? 0 : view.dropsAbove ? -1 : 1
            onChosen: {
                list.forceActiveFocus();
                view.sidebar.choose(key);
            }
            onExpansionToggled: view.sidebar.toggleRunner(value.runnerId)
            onMenuRequested: {
                rowMenu.row = value;
                rowMenu.key = key;
                rowMenu.popup();
            }
            onDragged: y => {
                view.dropIndex = list.indexAt(10, mapToItem(list.contentItem, 0, y).y);
                view.dropsAbove = view.dropIndex < index;
            }
            onDropped: {
                const destination = view.dropIndex;
                view.dropIndex = -1;
                view.session.commands.moveFavorite(key, destination);
            }
            onDragCancelled: view.dropIndex = -1
        }
    }

    FittedMenu {
        id: rowMenu

        property sidebarRow row
        property string key

        CommandItem {
            text: rowMenu.row.isFavorite ? qsTr("Remove from Favorites") : qsTr("Add to Favorites")
            isOffered: rowMenu.row.isProject
            onTriggered: view.session.commands.favoriteRow(rowMenu.key)
        }

        CommandItem {
            text: qsTr("Runner Settings…")
            isOffered: rowMenu.row.isRunner
            onTriggered: view.session.showSettings(rowMenu.row.runnerId)
        }
    }
}
