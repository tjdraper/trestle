import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// Opens a pairing window on a runner and shows its code, as a QR code and as text to
// copy, until a device pairs or the window expires (spec §12). It deletes itself as it closes, which
// closes an unused window.
Sheet {
    id: sheet

    required property RunnerLink link
    readonly property bool isPaired: form.pairedName !== ""

    function submit() {
        form.open(passwordField.text, forRunnerBox.checked);
        passwordField.clear();
    }

    onOpened: passwordField.forceActiveFocus()
    onClosed: sheet.destroy()

    PairDeviceForm {
        id: form

        link: sheet.link
    }

    contentItem: ColumnLayout {
        spacing: 12

        Label {
            Layout.fillWidth: true
            text: qsTr("Pair a Device with %1").arg(sheet.link.name)
            textFormat: Text.PlainText
            color: Theme.text
            font.bold: true
            wrapMode: Text.Wrap
        }

        ColumnLayout {
            visible: !form.isOpen
            spacing: 12

            Label {
                Layout.fillWidth: true
                text: qsTr("A paired device can run commands on %1 through its sessions, as SSH can. Your account password confirms you’re here.").arg(sheet.link.name)
                textFormat: Text.PlainText
                color: Theme.text
                wrapMode: Text.Wrap
            }

            Label {
                Layout.fillWidth: true
                visible: !form.listens
                text: qsTr("This runner listens only on its own computer, so another device can’t reach it. Give it a listen address under Network first.")
                color: Theme.orange
                wrapMode: Text.Wrap
            }

            TextField {
                id: passwordField

                Layout.fillWidth: true
                visible: form.listens
                enabled: !form.isOpening
                echoMode: TextInput.Password
                inputMethodHints: Qt.ImhHiddenText | Qt.ImhSensitiveData | Qt.ImhNoPredictiveText
                placeholderText: qsTr("Account password")
                onAccepted: sheet.submit()
            }

            CheckBox {
                id: forRunnerBox

                Layout.fillWidth: true
                leftPadding: 0
                visible: form.listens && form.allowsRunners
                text: qsTr("Pair another runner, so programs on it can drive this one’s sessions")
                contentItem: Label {
                    leftPadding: forRunnerBox.indicator.width + forRunnerBox.spacing
                    text: forRunnerBox.text
                    color: Theme.text
                    verticalAlignment: Text.AlignVCenter
                    wrapMode: Text.Wrap
                }
            }
        }

        ColumnLayout {
            visible: form.isOpen && !sheet.isPaired
            spacing: 12

            Label {
                Layout.fillWidth: true
                text: qsTr("On the other device, scan this code or paste the text below.")
                color: Theme.text
                wrapMode: Text.Wrap
            }

            QRCodeView {
                Layout.alignment: Qt.AlignHCenter
                Layout.preferredWidth: 260
                Layout.preferredHeight: 260
                visible: form.secondsLeft > 0
                text: form.code
                Accessible.role: Accessible.Graphic
                Accessible.name: qsTr("Pairing code as a QR code")
            }

            RowLayout {
                Layout.fillWidth: true
                visible: form.secondsLeft > 0
                spacing: 8

                Label {
                    Layout.fillWidth: true
                    text: form.code
                    textFormat: Text.PlainText
                    color: Theme.secondaryText
                    font.family: "monospace"
                    elide: Text.ElideMiddle
                }

                Button {
                    text: qsTr("Copy")
                    onClicked: form.copyCode()
                }
            }

            Label {
                text: form.secondsLeft > 0 ? qsTr("Expires in %1:%2").arg(Math.floor(form.secondsLeft / 60)).arg(String(form.secondsLeft % 60).padStart(2, "0")) : qsTr("Expired")
                color: Theme.secondaryText
            }
        }

        Label {
            Layout.fillWidth: true
            visible: sheet.isPaired
            text: qsTr("%1 paired with %2.").arg(form.pairedName).arg(sheet.link.name)
            textFormat: Text.PlainText
            color: Theme.green
            wrapMode: Text.Wrap
        }

        FailureLabel {
            text: form.failure
        }

        RowLayout {
            Layout.fillWidth: true
            spacing: 8

            Item {
                Layout.fillWidth: true
            }

            Button {
                text: form.isOpen && !sheet.isPaired ? qsTr("Cancel") : qsTr("Close")
                onClicked: sheet.close()
            }

            Button {
                visible: !form.isOpen
                enabled: form.listens && !form.isOpening && passwordField.text !== ""
                text: qsTr("Open Pairing Window")
                highlighted: true
                onClicked: sheet.submit()
            }
        }
    }
}
