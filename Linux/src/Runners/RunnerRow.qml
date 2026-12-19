import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

Rectangle {
    id: row

    required property RunnerLink link
    property bool isChosen: false
    property bool hasFocus: false

    signal clicked

    implicitHeight: content.implicitHeight + 16
    color: isChosen ? Theme.selection : "transparent"
    border.width: hasFocus ? 1 : 0
    border.color: Theme.accent
    Accessible.role: Accessible.ListItem
    Accessible.name: row.link.name
    Accessible.description: row.link.statusSummary
    Accessible.selected: row.isChosen
    Accessible.onPressAction: row.clicked()

    RowLayout {
        id: content

        anchors.left: parent.left
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        anchors.leftMargin: 14
        anchors.rightMargin: 14
        spacing: 10

        RunnerStatusDot {
            link: row.link
        }

        ColumnLayout {
            Layout.fillWidth: true
            spacing: 1

            Label {
                Layout.fillWidth: true
                text: row.link.name
                textFormat: Text.PlainText
                color: Theme.text
                elide: Text.ElideRight
            }

            Label {
                Layout.fillWidth: true
                text: row.link.isLocal ? qsTr("This computer") : row.link.statusSummary
                color: Theme.secondaryText
                elide: Text.ElideRight
            }
        }
    }

    MouseArea {
        anchors.fill: parent
        onClicked: row.clicked()
    }
}
