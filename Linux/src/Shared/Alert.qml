pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// Asks a person to confirm something. `confirm` does it, and Escape or Cancel doesn't.
Sheet {
    id: alert

    required property string message
    required property string informative
    required property string confirm
    // False when there's nothing to decide, only to read.
    property bool canCancel: true

    signal confirmed

    function answer() {
        alert.close();
        alert.confirmed();
    }

    // Qt matches a closed dialog's shortcut while its window is active, so it's only on while shown.
    Shortcut {
        sequences: ["Return", "Enter"]
        enabled: alert.visible
        onActivated: alert.answer()
    }

    contentItem: ColumnLayout {
        spacing: 8

        Label {
            Layout.fillWidth: true
            text: alert.message
            textFormat: Text.PlainText
            color: Theme.text
            font.bold: true
            wrapMode: Text.Wrap
        }

        Label {
            Layout.fillWidth: true
            text: alert.informative
            textFormat: Text.PlainText
            color: Theme.secondaryText
            wrapMode: Text.Wrap
        }

        RowLayout {
            Layout.fillWidth: true
            Layout.topMargin: 12
            spacing: 8

            Item {
                Layout.fillWidth: true
            }

            Button {
                visible: alert.canCancel
                text: qsTr("Cancel")
                onClicked: alert.close()
            }

            Button {
                text: alert.confirm
                highlighted: true
                onClicked: alert.answer()
            }
        }
    }
}
