pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// The session's downloads under its transcript, each with its progress and a way to stop it, and why any
// file couldn't be used.
Rectangle {
    id: bar

    required property FileDownloads downloads
    required property string sessionId
    required property int pixels
    property var shown: downloads.of(sessionId)

    implicitHeight: column.implicitHeight + 20
    visible: shown.length > 0
    color: Theme.window
    onSessionIdChanged: shown = downloads.of(sessionId)

    Connections {
        target: bar.downloads

        function onChanged() {
            bar.shown = bar.downloads.of(bar.sessionId);
        }
    }

    Rectangle {
        anchors.left: parent.left
        anchors.right: parent.right
        height: 1
        color: Theme.separator
    }

    SessionColumn {
        id: column

        anchors.left: parent.left
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        pixels: bar.pixels
        spacing: 8

        Repeater {
            model: bar.shown

            delegate: RowLayout {
                id: row

                required property fileDownload modelData
                readonly property bool isRunning: modelData.failure === ""

                Layout.fillWidth: true
                spacing: 10

                SymbolIcon {
                    name: row.isRunning ? "down" : "warning"
                    tint: row.isRunning ? Theme.secondaryText : Theme.orange
                }

                ColumnLayout {
                    Layout.fillWidth: true
                    spacing: 2

                    Label {
                        Layout.fillWidth: true
                        text: row.modelData.name
                        textFormat: Text.PlainText
                        color: Theme.text
                        elide: Text.ElideMiddle
                    }

                    ProgressBar {
                        Layout.fillWidth: true
                        visible: row.isRunning
                        indeterminate: row.modelData.fraction < 0
                        value: Math.max(0, row.modelData.fraction)
                    }

                    Label {
                        Layout.fillWidth: true
                        visible: text !== ""
                        text: row.isRunning ? row.modelData.amount : row.modelData.failure
                        textFormat: Text.PlainText
                        color: Theme.secondaryText
                        wrapMode: Text.Wrap
                    }
                }

                SymbolButton {
                    text: row.isRunning ? qsTr("Stop Downloading") : qsTr("Dismiss")
                    symbol: "cross"
                    onClicked: bar.downloads.cancel(row.modelData.downloadId)
                }
            }
        }
    }
}
