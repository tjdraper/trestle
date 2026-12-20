pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// The transcript's page with the theme passed in, a button to jump to the end while it's out of view,
// and the menus a right click and a path show.
Item {
    id: view

    required property SessionTab tab
    required property SessionSettings settings
    // One of the settings' widths.
    required property string conversationWidth
    readonly property TranscriptBridge bridge: tab.transcript
    readonly property TranscriptPage page: bridge?.page as TranscriptPage

    function sendAppearance() {
        bridge?.setAppearance(Theme.dark, Theme.roles, conversationWidth);
    }

    // Only once someone looks, so a window restored with many tabs doesn't load them all.
    function showPage() {
        if (!visible || bridge === null) {
            return;
        }
        sendAppearance();
        if (bridge.page === null) {
            TranscriptPages.give(bridge);
        }
        page.parent = holder;
        page.anchors.fill = holder;
    }

    onVisibleChanged: showPage()
    onBridgeChanged: showPage()
    onConversationWidthChanged: sendAppearance()
    Component.onCompleted: showPage()

    Connections {
        target: Theme

        function onChanged() {
            view.sendAppearance();
        }
    }

    Connections {
        target: view.settings

        function onChanged() {
            view.sendAppearance();
        }
    }

    Connections {
        target: view.bridge

        function onFileMenuRequested(path: string, x: real, y: real) {
            // The click that closed this path's menu doesn't open it again.
            if (path === press.closedPath) {
                return;
            }
            fileMenu.path = path;
            fileMenu.popup(holder, x, y);
        }
    }

    Connections {
        target: view.page

        function onMenuRequested(position: point, selectedText: string, linkUrl: url) {
            pageMenu.hasSelection = selectedText !== "";
            pageMenu.link = linkUrl.toString();
            pageMenu.popup(holder, position.x, position.y);
        }
    }

    WholePixels {
        id: pixels

        anchors.fill: parent
    }

    Item {
        id: holder

        x: pixels.area.x
        y: pixels.area.y
        width: pixels.area.width
        height: pixels.area.height
    }

    UnpaintedEdges {
        anchors.fill: holder
        page: view.page
    }

    // Over the page, which takes every press, and only watching. The page hears of a press only after the
    // press has closed an open menu.
    Item {
        id: press

        property string closingPath
        property string closedPath

        anchors.fill: holder

        PointHandler {
            acceptedButtons: Qt.LeftButton
            onActiveChanged: {
                if (active) {
                    press.closedPath = press.closingPath;
                }
            }
        }
    }

    FileMenu {
        id: fileMenu

        files: view.tab.files
        onAboutToHide: {
            press.closingPath = path;
            Qt.callLater(() => press.closingPath = "");
        }
    }

    FittedMenu {
        id: pageMenu

        property bool hasSelection: false
        property string link

        CommandItem {
            text: qsTr("Copy")
            enabled: pageMenu.hasSelection
            onTriggered: view.page.triggerWebAction(TranscriptPage.Copy)
        }

        CommandItem {
            text: qsTr("Copy Link")
            isOffered: pageMenu.link !== ""
            onTriggered: view.page.triggerWebAction(TranscriptPage.CopyLinkToClipboard)
        }

        MenuSeparator {}

        CommandItem {
            text: qsTr("Select All")
            onTriggered: view.page.triggerWebAction(TranscriptPage.SelectAll)
        }
    }

    AbstractButton {
        id: jump

        anchors.right: parent.right
        anchors.bottom: parent.bottom
        anchors.rightMargin: 28
        anchors.bottomMargin: 14
        width: 34
        height: 34
        visible: !(view.bridge?.isAtEnd ?? true)
        focusPolicy: Qt.NoFocus
        Accessible.name: qsTr("Jump to End")
        ToolTip.text: qsTr("Jump to the end (Ctrl+Down)")
        ToolTip.visible: hovered
        ToolTip.delay: 600
        onClicked: view.bridge.scroll("end")

        background: Rectangle {
            radius: width / 2
            color: jump.hovered ? Theme.fill : Theme.window
            border.color: Theme.separator
        }

        contentItem: Item {
            SymbolIcon {
                anchors.centerIn: parent
                name: "down"
                tint: Theme.text
            }
        }
    }

    Rectangle {
        anchors.centerIn: parent
        width: loading.implicitWidth + 32
        height: loading.implicitHeight + 24
        radius: Math.min(10, Theme.radius)
        color: Theme.window
        border.color: Theme.separator
        // Most sessions show before a person would notice, where a sign would only flicker.
        visible: loadingDelay.hasPassed && (view.bridge?.isWaiting ?? false) && (view.tab.follower?.note ?? "") === ""

        RowLayout {
            id: loading

            anchors.centerIn: parent
            spacing: 8

            BusyIndicator {
                Layout.preferredWidth: 22
                Layout.preferredHeight: 22
            }

            Label {
                text: qsTr("Loading…")
                color: Theme.text
            }
        }
    }

    Timer {
        id: loadingDelay

        property bool hasPassed: false
        readonly property bool waits: view.bridge?.isWaiting ?? false

        interval: 400
        running: waits
        onWaitsChanged: hasPassed = false
        onTriggered: hasPassed = true
    }
}
