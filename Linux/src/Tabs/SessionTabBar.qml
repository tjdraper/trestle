pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls

import Trestle

// The window's tabs, each as wide as the others, as macOS draws its own, with its session's status. A
// tab is selected as it's pressed, closed with its button or a middle click, and dragged to another
// place in the bar, onto another window, or out of every window into a new one.
Rectangle {
    id: tabBar

    required property AppSession session
    required property TabWindow window
    required property WindowTabs tabs
    required property bool isWindowActive
    required property string tabFormat
    // Where a tab being dragged over the bar would go, or -1.
    property int dropSlot: -1
    readonly property real tabWidth: (width - newTabButton.width - controls.width - notices.width) / Math.max(1, tabs.count)

    signal newTabRequested

    // The place among the tabs nearest `x`, from 0 before the first to the count after the last.
    function slotAt(x: real): int {
        return Math.max(0, Math.min(tabs.count, Math.round(x / tabWidth)));
    }

    implicitHeight: 32
    color: Theme.window

    Rectangle {
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.bottom: parent.bottom
        height: 1
        color: Theme.separator
    }

    Row {
        anchors.left: parent.left
        anchors.top: parent.top
        anchors.bottom: parent.bottom

        Repeater {
            model: tabBar.tabs

            delegate: Rectangle {
                id: tabItem

                required property SessionTab tab
                required property int index
                readonly property bool isSelected: tabBar.tabs.currentIndex === index
                readonly property color textColor: !tabBar.isWindowActive ? Theme.tertiaryText : isSelected ? Theme.text : Theme.secondaryText

                width: tabBar.tabWidth
                height: tabBar.height
                color: isSelected ? Theme.content : Theme.window
                Accessible.role: Accessible.PageTab
                Accessible.name: tab.title
                Accessible.description: tab.status.title
                Accessible.selected: isSelected
                Accessible.onPressAction: tabBar.tabs.select(index)

                Drag.dragType: Drag.Automatic
                Drag.supportedActions: Qt.MoveAction
                Drag.proposedAction: Qt.MoveAction
                Drag.mimeData: {
                    const data = {};
                    data[tabBar.tabFormat] = tabItem.tab.key;
                    return data;
                }
                Drag.active: dragHandler.active
                Drag.onDragStarted: tabBar.session.tabs.tabDragStarted(tabItem.tab)
                Drag.onDragFinished: dropAction => tabBar.session.tabs.tabDragFinished(dropAction)

                Rectangle {
                    anchors.fill: parent
                    color: Theme.fill
                    visible: hover.hovered && !tabItem.isSelected
                }

                Rectangle {
                    anchors.right: parent.right
                    anchors.verticalCenter: parent.verticalCenter
                    width: 1
                    height: parent.height - 10
                    color: Theme.separator
                    visible: tabItem.index < tabBar.tabs.count - 1
                }

                Row {
                    anchors.centerIn: parent
                    spacing: 6

                    SessionStatusIcon {
                        id: statusIcon

                        anchors.verticalCenter: parent.verticalCenter
                        status: tabItem.tab.status
                    }

                    Label {
                        anchors.verticalCenter: parent.verticalCenter
                        width: Math.min(implicitWidth, tabItem.width - 56 - (statusIcon.visible ? statusIcon.width + 6 : 0))
                        text: tabItem.tab.title
                        textFormat: Text.PlainText
                        color: tabItem.textColor
                        font.bold: tabItem.isSelected
                        elide: Text.ElideRight
                    }
                }

                ToolTip.text: tabItem.tab.help + (tabItem.tab.status.title === "" ? "" : "\n" + tabItem.tab.status.title)
                ToolTip.visible: hover.hovered && !dragHandler.active
                ToolTip.delay: 800

                HoverHandler {
                    id: hover
                }

                TapHandler {
                    acceptedButtons: Qt.LeftButton
                    onPressedChanged: {
                        if (!pressed) {
                            return;
                        }
                        tabBar.tabs.select(tabItem.index);
                        // Ready by the time the press becomes a drag, which shows the tab under the pointer.
                        tabItem.grabToImage(result => tabItem.Drag.imageSource = result.url, Qt.size(tabItem.width, tabItem.height));
                    }
                }

                TapHandler {
                    acceptedButtons: Qt.MiddleButton
                    onTapped: tabBar.session.tabs.closeTab(tabItem.tab)
                }

                DragHandler {
                    id: dragHandler

                    target: null
                }

                AbstractButton {
                    id: closeButton

                    anchors.left: parent.left
                    anchors.leftMargin: 6
                    anchors.verticalCenter: parent.verticalCenter
                    width: 18
                    height: 18
                    visible: hover.hovered
                    focusPolicy: Qt.NoFocus
                    Accessible.name: qsTr("Close Tab")
                    onClicked: tabBar.session.tabs.closeTab(tabItem.tab)

                    background: Rectangle {
                        radius: 4
                        color: Theme.fill
                        visible: closeButton.hovered
                    }

                    contentItem: SymbolIcon {
                        name: "cross"
                        tint: tabItem.textColor
                    }
                }
            }
        }
    }

    // How this window's sessions show, while one is in front.
    Row {
        id: controls

        readonly property SessionSettings settings: tabBar.session.sessionSettings
        readonly property string sessionWidth: tabBar.tabs.sessionWidth || settings.width
        readonly property bool fitsPills: tabBar.width > 760

        anchors.right: notices.left
        anchors.verticalCenter: parent.verticalCenter
        width: visible ? implicitWidth : 0
        visible: tabBar.tabs.current !== null && !tabBar.tabs.current.isDashboard
        leftPadding: 6
        rightPadding: 8
        spacing: 10

        WidthPills {
            anchors.verticalCenter: parent.verticalCenter
            visible: controls.fitsPills
            current: controls.sessionWidth
            onChosen: width => tabBar.tabs.sessionWidth = width
        }

        WidthMenuButton {
            anchors.verticalCenter: parent.verticalCenter
            visible: !controls.fitsPills
            current: controls.sessionWidth
            onChosen: width => tabBar.tabs.sessionWidth = width
        }

        TextSizeControl {
            anchors.verticalCenter: parent.verticalCenter
            settings: controls.settings
        }
    }

    NoticesButton {
        id: notices

        anchors.right: parent.right
        anchors.top: parent.top
        anchors.bottom: parent.bottom
        window: tabBar.window
    }

    AbstractButton {
        id: newTabButton

        anchors.right: controls.left
        anchors.top: parent.top
        anchors.bottom: parent.bottom
        width: 32
        focusPolicy: Qt.NoFocus
        Accessible.name: qsTr("New Session")
        onClicked: tabBar.newTabRequested()

        ToolTip.text: qsTr("New Session (Ctrl+N)")
        ToolTip.visible: hovered
        ToolTip.delay: 800

        background: Rectangle {
            color: Theme.fill
            visible: newTabButton.hovered
        }

        contentItem: Item {
            SymbolIcon {
                anchors.centerIn: parent
                name: "plus"
                tint: tabBar.isWindowActive ? Theme.secondaryText : Theme.tertiaryText
            }
        }
    }

    Rectangle {
        x: Math.min(tabBar.dropSlot * tabBar.tabWidth, tabBar.width - notices.width - controls.width - newTabButton.width - width)
        width: 2
        height: parent.height
        color: Theme.accent
        visible: tabBar.dropSlot >= 0
    }
}
