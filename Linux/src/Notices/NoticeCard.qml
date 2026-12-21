pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// One notice: its title and text wrapped to as many lines as they need, and its buttons below.
Rectangle {
    id: card

    required property notice notice

    signal performed(noticeAction action)

    implicitHeight: column.implicitHeight + 20
    radius: Math.min(8, Theme.radius)
    color: Theme.content
    border.color: Theme.separator

    ColumnLayout {
        id: column

        anchors.fill: parent
        anchors.margins: 10
        spacing: 8

        RowLayout {
            Layout.fillWidth: true
            spacing: 8

            SymbolIcon {
                Layout.alignment: Qt.AlignTop
                name: card.notice.symbol
                tint: Theme.orange
            }

            ColumnLayout {
                Layout.fillWidth: true
                spacing: 2

                Label {
                    Layout.fillWidth: true
                    text: card.notice.title
                    textFormat: Text.PlainText
                    color: Theme.text
                    font.bold: true
                    wrapMode: Text.Wrap
                }

                Label {
                    Layout.fillWidth: true
                    text: card.notice.detail
                    textFormat: Text.PlainText
                    color: Theme.secondaryText
                    wrapMode: Text.Wrap
                }
            }
        }

        RowLayout {
            Layout.alignment: Qt.AlignRight
            spacing: 6
            visible: card.notice.isBusy || card.notice.actions.length > 0

            BusyIndicator {
                Layout.preferredWidth: 20
                Layout.preferredHeight: 20
                visible: card.notice.isBusy
            }

            Repeater {
                model: card.notice.actions

                delegate: Button {
                    required property noticeAction modelData

                    text: modelData.title
                    visible: !card.notice.isBusy
                    onClicked: card.performed(modelData)
                }
            }
        }
    }
}
