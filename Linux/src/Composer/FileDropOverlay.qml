pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls

import Trestle

// Takes files dropped anywhere on a tab. While they're over it, it splits in two: one side attaches them
// to the prompt and the other puts their paths in the text, even for a runner elsewhere, where a path can
// still be a start to edit.
DropArea {
    id: area

    required property Composer composer
    required property PromptEditor editor
    readonly property bool isSideBySide: width >= height * 0.8
    readonly property bool attaches: isSideBySide ? drag.x < width / 2 : drag.y < height / 2

    keys: ["text/uri-list"]
    onEntered: drag => drag.accepted = !composer.isHeld && drag.urls.some(url => url.toString().startsWith("file:"))
    onDropped: drop => {
        if (attaches) {
            composer.attach(drop.urls);
        } else {
            composer.insertPaths(drop.urls, editor.textArea.selectionStart, editor.textArea.selectionEnd);
        }
        drop.accept(Qt.CopyAction);
    }

    Rectangle {
        anchors.fill: parent
        visible: area.containsDrag
        color: Theme.window
        opacity: 0.94

        Repeater {
            model: [
                {
                    title: qsTr("Attach"),
                    symbol: "paperclip"
                },
                {
                    title: qsTr("Insert Path"),
                    symbol: "cursor"
                }
            ]

            delegate: Rectangle {
                id: side

                required property int index
                required property var modelData
                readonly property bool isTarget: area.attaches === (index === 0)

                x: area.isSideBySide ? 8 + index * (width + 8) : 8
                y: area.isSideBySide ? 8 : 8 + index * (height + 8)
                width: area.isSideBySide ? (area.width - 24) / 2 : area.width - 16
                height: area.isSideBySide ? area.height - 16 : (area.height - 24) / 2
                radius: Math.min(10, Theme.radius)
                color: isTarget ? Theme.fill : "transparent"
                border.width: isTarget ? 3 : 1
                border.color: isTarget ? Theme.accent : Theme.separator

                Row {
                    anchors.centerIn: parent
                    spacing: 10

                    SymbolIcon {
                        anchors.verticalCenter: parent.verticalCenter
                        width: 22
                        height: 22
                        name: side.modelData.symbol
                        tint: side.isTarget ? Theme.accent : Theme.secondaryText
                    }

                    Label {
                        text: side.modelData.title
                        color: side.isTarget ? Theme.accent : Theme.secondaryText
                        font.pointSize: Application.font.pointSize * 1.3
                        font.bold: true
                    }
                }
            }
        }
    }
}
