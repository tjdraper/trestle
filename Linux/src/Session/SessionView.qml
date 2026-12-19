pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// A session's tab: what was said in it, as plain text, until the transcript and the composer take its
// place (G3).
FocusScope {
    id: view

    required property SessionTab tab
    readonly property SessionFollower follower: tab.follower

    // At the message a search matched, or its end, where the newest is.
    function settle() {
        if (!(follower?.isLoaded ?? false)) {
            return;
        }
        const row = follower.takeJump();
        if (row >= 0) {
            list.positionViewAtIndex(row, ListView.Beginning);
        } else {
            list.positionViewAtEnd();
        }
    }

    Connections {
        target: view.follower
        property bool wasLoaded: false

        function onChanged() {
            const isLoaded = view.follower.isLoaded;
            if (isLoaded && !wasLoaded) {
                Qt.callLater(view.settle);
            }
            wasLoaded = isLoaded;
        }

        function onJumpRequested() {
            Qt.callLater(view.settle);
        }
    }

    Component.onCompleted: Qt.callLater(settle)

    Rectangle {
        anchors.fill: parent
        color: Theme.content
    }

    ColumnLayout {
        anchors.fill: parent
        spacing: 0

        Label {
            Layout.fillWidth: true
            padding: 10
            visible: text !== ""
            text: view.follower?.note ?? ""
            textFormat: Text.PlainText
            color: Theme.secondaryText
            horizontalAlignment: Text.AlignHCenter
            wrapMode: Text.Wrap

            background: Rectangle {
                color: Theme.window
            }
        }

        ListView {
            id: list

            // Follows what comes in only while its end is showing.
            property bool isAtEnd: true

            Layout.fillWidth: true
            Layout.fillHeight: true
            focus: true
            clip: true
            spacing: 14
            topMargin: 16
            bottomMargin: 16
            boundsBehavior: Flickable.StopAtBounds
            model: view.follower?.messages ?? null
            ScrollBar.vertical: ScrollBar {}
            Accessible.role: Accessible.List
            Accessible.name: qsTr("Messages")
            Keys.onUpPressed: flick(0, 900)
            Keys.onDownPressed: flick(0, -900)
            onMovementEnded: isAtEnd = atYEnd
            onContentHeightChanged: stayAtEnd()
            onHeightChanged: stayAtEnd()

            function stayAtEnd() {
                if (isAtEnd && !moving) {
                    Qt.callLater(positionViewAtEnd);
                }
            }

            delegate: Item {
                id: message

                required property string text
                required property bool isPerson

                width: list.width
                height: bubble.height

                Rectangle {
                    id: bubble

                    anchors.horizontalCenter: parent.horizontalCenter
                    width: Math.min(parent.width - 32, 760)
                    height: words.implicitHeight + (message.isPerson ? 20 : 0)
                    color: message.isPerson ? Theme.fill : "transparent"
                    radius: Math.min(8, Theme.radius)

                    TextEdit {
                        id: words

                        anchors.left: parent.left
                        anchors.right: parent.right
                        anchors.verticalCenter: parent.verticalCenter
                        anchors.leftMargin: message.isPerson ? 12 : 0
                        anchors.rightMargin: message.isPerson ? 12 : 0
                        text: message.text
                        textFormat: TextEdit.PlainText
                        color: Theme.text
                        selectionColor: Theme.accent
                        selectedTextColor: Theme.accentText
                        readOnly: true
                        selectByMouse: true
                        wrapMode: TextEdit.Wrap
                    }
                }
            }
        }

        Label {
            Layout.fillWidth: true
            padding: 10
            text: qsTr("Trestle for Linux can only show a session’s messages for now. Reply from another device, or with the trestle command.")
            color: Theme.secondaryText
            horizontalAlignment: Text.AlignHCenter
            wrapMode: Text.Wrap

            background: Rectangle {
                color: Theme.window
            }
        }
    }
}
