pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// How to give Trestle the AppArmor profile that lets Chromium wall each transcript page off whole,
// on a system that allows user namespaces only to apps with one.
Sheet {
    id: sheet

    required property TranscriptSandbox sandbox
    readonly property string loadCommand: "sudo apparmor_parser -r " + sandbox.profilePath

    width: Math.min(560, parent ? parent.width - 40 : 560)

    // Selecting all and copying is the only way to the clipboard from QML.
    component CopyableText: ColumnLayout {
        id: copyable

        required property string text

        Layout.fillWidth: true
        spacing: 6

        TextArea {
            id: area

            Layout.fillWidth: true
            text: copyable.text
            textFormat: TextEdit.PlainText
            readOnly: true
            selectByMouse: true
            wrapMode: TextEdit.Wrap
            font.family: "monospace"
            color: Theme.text
            background: Rectangle {
                color: Theme.content
                border.color: Theme.separator
                radius: Math.min(6, Theme.radius)
            }
        }

        Button {
            Layout.alignment: Qt.AlignRight
            text: qsTr("Copy")
            onClicked: {
                area.selectAll();
                area.copy();
                area.deselect();
            }
        }
    }

    contentItem: ColumnLayout {
        spacing: 12

        Label {
            Layout.fillWidth: true
            text: qsTr("Turn On the Transcript’s Whole Sandbox")
            color: Theme.text
            font.bold: true
            wrapMode: Text.Wrap
        }

        Label {
            Layout.fillWidth: true
            text: qsTr("Chromium keeps each transcript page in a sandbox, so text from an agent can’t reach the rest of this computer. "
                       + "Here it runs with its system call filter alone, without the namespaces that wall a page off, since AppArmor "
                       + "allows them only to apps it has a profile for.")
            color: Theme.secondaryText
            wrapMode: Text.Wrap
        }

        Label {
            Layout.fillWidth: true
            text: qsTr("1. Save this as %1, such as with sudoedit:").arg(sheet.sandbox.profilePath)
            textFormat: Text.PlainText
            color: Theme.text
            wrapMode: Text.Wrap
        }

        CopyableText {
            text: sheet.sandbox.profile
        }

        Label {
            Layout.fillWidth: true
            text: qsTr("2. Load it:")
            color: Theme.text
        }

        CopyableText {
            text: sheet.loadCommand
        }

        Label {
            Layout.fillWidth: true
            text: qsTr("3. Quit Trestle and open it again.")
            color: Theme.text
        }

        Label {
            Layout.fillWidth: true
            visible: sheet.sandbox.isAppImage
            text: qsTr("An AppImage runs from a folder whose name changes each time it starts, so the profile names every folder like it. "
                       + "A program you run could start from such a folder to use namespaces too.")
            color: Theme.secondaryText
            wrapMode: Text.Wrap
        }

        Button {
            Layout.alignment: Qt.AlignRight
            text: qsTr("Done")
            highlighted: true
            onClicked: sheet.close()
        }
    }
}
