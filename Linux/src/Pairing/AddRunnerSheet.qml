import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// Pairs with a runner on another computer. It deletes itself as it closes.
Sheet {
    id: sheet

    required property RunnersStore runners

    signal paired(link: RunnerLink)

    closePolicy: form.isPairing ? Popup.NoAutoClose : Popup.CloseOnEscape
    onOpened: codeArea.forceActiveFocus()
    onClosed: sheet.destroy()

    AddRunnerForm {
        id: form

        runners: sheet.runners
        onPaired: link => {
            sheet.paired(link);
            sheet.close();
        }
    }

    // Qt matches a closed dialog's shortcut while its window is active, so it's only on while shown.
    Shortcut {
        sequences: ["Return", "Enter"]
        enabled: sheet.visible && !form.isPairing && form.code !== ""
        onActivated: form.pair(passwordField.text)
    }

    contentItem: ColumnLayout {
        spacing: 12

        Label {
            text: qsTr("Add a Runner")
            color: Theme.text
            font.bold: true
        }

        Label {
            Layout.fillWidth: true
            text: qsTr("On a device already paired with the runner, or at its computer, open a pairing window: Pair a Device in Trestle, or trestle pair in a terminal. Then paste its code here.")
            color: Theme.text
            wrapMode: Text.Wrap
        }

        ScrollView {
            Layout.fillWidth: true
            Layout.preferredHeight: 90

            TextArea {
                id: codeArea

                text: form.code
                textFormat: TextEdit.PlainText
                placeholderText: "trestle-pair-1.…"
                wrapMode: TextEdit.WrapAnywhere
                font.family: "monospace"
                enabled: !form.isPairing
                KeyNavigation.priority: KeyNavigation.BeforeItem
                KeyNavigation.tab: pictureButton
                Accessible.name: qsTr("Pairing code")
                onTextChanged: form.code = text
                // A code is one line, so Return goes on rather than adding another.
                Keys.onReturnPressed: passwordField.forceActiveFocus()
                Keys.onEnterPressed: passwordField.forceActiveFocus()
            }
        }

        Button {
            id: pictureButton

            text: qsTr("Read a QR Code from a Picture…")
            enabled: !form.isPairing
            onClicked: form.choosePicture(Window.window)
        }

        Label {
            Layout.fillWidth: true
            text: qsTr("Your account password confirms you’re here, now and when you open a pairing window on that runner from this computer. It stays on this computer.")
            color: Theme.text
            wrapMode: Text.Wrap
        }

        TextField {
            id: passwordField

            Layout.fillWidth: true
            enabled: !form.isPairing
            echoMode: TextInput.Password
            inputMethodHints: Qt.ImhHiddenText | Qt.ImhSensitiveData | Qt.ImhNoPredictiveText
            placeholderText: qsTr("Account password")
        }

        FailureLabel {
            text: form.failure
        }

        RowLayout {
            Layout.fillWidth: true
            spacing: 8

            BusyIndicator {
                Layout.preferredWidth: 24
                Layout.preferredHeight: 24
                visible: form.isPairing
            }

            Item {
                Layout.fillWidth: true
            }

            Button {
                text: qsTr("Cancel")
                enabled: !form.isPairing
                onClicked: sheet.close()
            }

            Button {
                text: qsTr("Pair")
                highlighted: true
                enabled: form.code !== "" && passwordField.text !== "" && !form.isPairing
                onClicked: form.pair(passwordField.text)
            }
        }
    }
}
