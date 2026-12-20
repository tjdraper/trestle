pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls

import Trestle

// The commands or files matching what's typed, above the box. The arrows move the selection, and Return,
// Tab, or a click chooses one.
Rectangle {
    id: view

    required property PromptCompleter completer
    readonly property int rowHeight: Math.ceil(metrics.height) + 8

    height: Math.min(list.count, 8) * rowHeight + 8
    visible: list.count > 0
    color: Theme.window
    border.color: Theme.separator
    radius: Math.min(8, Theme.radius)

    FontMetrics {
        id: metrics
    }

    ListView {
        id: list

        anchors.fill: parent
        anchors.margins: 4
        clip: true
        model: view.completer.items
        currentIndex: view.completer.selected
        boundsBehavior: Flickable.StopAtBounds
        highlightMoveDuration: 0
        ScrollBar.vertical: ScrollBar {}
        Accessible.role: Accessible.List
        Accessible.name: qsTr("Suggestions")

        delegate: Rectangle {
            id: row

            required property int index
            required property completionItem modelData

            width: list.width
            height: view.rowHeight
            color: ListView.isCurrentItem ? Theme.selection : hover.hovered ? Theme.fill : "transparent"
            radius: Math.min(5, Theme.radius)
            Accessible.role: Accessible.ListItem
            Accessible.name: modelData.title

            HoverHandler {
                id: hover
            }

            TapHandler {
                onTapped: view.completer.complete(row.index)
            }

            SymbolIcon {
                id: icon

                anchors.left: parent.left
                anchors.leftMargin: 8
                anchors.verticalCenter: parent.verticalCenter
                width: visible ? 14 : 0
                height: 14
                visible: row.modelData.symbol !== ""
                name: row.modelData.symbol
            }

            Label {
                id: title

                anchors.left: icon.right
                anchors.leftMargin: icon.visible ? 6 : 0
                anchors.verticalCenter: parent.verticalCenter
                width: Math.min(implicitWidth, row.width * 0.6)
                text: row.modelData.title
                textFormat: Text.PlainText
                color: Theme.text
                font.bold: true
                elide: Text.ElideMiddle
            }

            Label {
                anchors.left: title.right
                anchors.right: parent.right
                anchors.leftMargin: 10
                anchors.rightMargin: 8
                anchors.verticalCenter: parent.verticalCenter
                text: row.modelData.detail
                textFormat: Text.PlainText
                color: Theme.secondaryText
                elide: icon.visible ? Text.ElideLeft : Text.ElideRight
            }
        }
    }
}
