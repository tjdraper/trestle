import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// Check for Updates…: the update that's waiting, with a button to install it, or what a check
// found, standing in for Sparkle's window on the Mac.
Sheet {
    id: sheet

    required property AppUpdater updater
    property string answer: ""

    readonly property bool hasNotes: !updater.isChecking && updater.waitingNotes !== ""

    width: Math.min(hasNotes ? 560 : 420, parent ? parent.width - 40 : 420)

    Component.onCompleted: {
        if (updater.waitingVersion === "") {
            updater.checkNow();
        }
    }

    Connections {
        target: sheet.updater

        function onAnswered(message: string) {
            sheet.answer = message;
        }
    }

    contentItem: ColumnLayout {
        spacing: 12

        RowLayout {
            spacing: 8
            visible: sheet.updater.isChecking

            BusyIndicator {
                Layout.preferredWidth: 20
                Layout.preferredHeight: 20
            }

            Label {
                text: qsTr("Checking for updates…")
                color: Theme.text
            }
        }

        Label {
            Layout.fillWidth: true
            visible: !sheet.updater.isChecking && sheet.updater.waitingVersion !== ""
            text: qsTr("Trestle %1 is available").arg(sheet.updater.waitingVersion)
            color: Theme.text
            font.bold: true
        }

        Label {
            Layout.fillWidth: true
            visible: !sheet.updater.isChecking && sheet.updater.waitingVersion !== ""
            text: qsTr("You have %1. Installing it restarts Trestle, and this computer’s runner once the turns under way finish.")
                .arg(sheet.updater.currentVersion)
            color: Theme.secondaryText
            wrapMode: Text.Wrap
        }

        ScrollView {
            id: scroll

            Layout.fillWidth: true
            Layout.preferredHeight: Math.min(notes.implicitHeight, 320)
            visible: sheet.hasNotes
            contentWidth: availableWidth

            TextArea {
                id: notes

                readonly property string markdown: sheet.updater.waitingNotes

                // Filling the document leaves the cursor at its end, and the scroll view follows it.
                function showFromTheTop() {
                    releaseNotes.show(textDocument, markdown, font, Theme.accent);
                    cursorPosition = 0;
                }

                padding: 10
                readOnly: true
                selectByMouse: true
                wrapMode: TextEdit.Wrap
                color: Theme.text
                selectionColor: Theme.accent
                selectedTextColor: Theme.accentText
                Accessible.name: qsTr("What’s new")
                background: Rectangle {
                    color: Theme.content
                    border.color: Theme.separator
                    radius: Math.min(6, Theme.radius)
                }
                Component.onCompleted: showFromTheTop()
                onMarkdownChanged: showFromTheTop()
                onLinkActivated: link => {
                    if (link.startsWith("https://")) {
                        Qt.openUrlExternally(link);
                    }
                }

                ReleaseNotes {
                    id: releaseNotes
                }
            }
        }

        Label {
            Layout.fillWidth: true
            visible: !sheet.updater.isChecking && sheet.updater.waitingVersion === ""
            text: sheet.answer
            textFormat: Text.PlainText
            color: Theme.text
            wrapMode: Text.Wrap
        }

        FailureLabel {
            text: sheet.updater.failure
        }

        RowLayout {
            Layout.alignment: Qt.AlignRight
            spacing: 8

            BusyIndicator {
                Layout.preferredWidth: 20
                Layout.preferredHeight: 20
                visible: sheet.updater.isInstalling
            }

            Button {
                text: sheet.updater.waitingVersion === "" ? qsTr("OK") : qsTr("Later")
                enabled: !sheet.updater.isInstalling
                onClicked: sheet.close()
            }

            Button {
                visible: sheet.updater.waitingVersion !== ""
                text: qsTr("Install and Restart")
                highlighted: true
                enabled: !sheet.updater.isInstalling && !sheet.updater.isChecking
                onClicked: sheet.updater.install()
            }
        }
    }
}
