pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts
import QtQuick.Templates as T

import Trestle

// A login's steps: what the command asks, a link to open, and the code the person pastes back
// (spec §6). Shown in the sheet and in the first run.
ColumnLayout {
    id: view

    required property RunnerLink link
    readonly property LineLogin login: link.login
    readonly property int loginState: login?.state ?? LineLogin.Running
    readonly property bool expectsInput: login?.expectsInput ?? false

    // The button that puts the login away, once it has ended.
    readonly property T.AbstractButton doneButton: loginState === LineLogin.Running ? null : endButton

    function send() {
        if (codeField.text.trim() === "") {
            return;
        }
        view.link.sendLoginInput(codeField.text);
        codeField.clear();
    }

    spacing: 12
    onExpectsInputChanged: {
        if (expectsInput) {
            codeField.forceActiveFocus();
        }
    }

    RowLayout {
        visible: view.loginState === LineLogin.Running && (view.login?.steps.length ?? 0) === 0
        spacing: 8

        BusyIndicator {
            Layout.preferredWidth: 24
            Layout.preferredHeight: 24
        }

        Label {
            text: qsTr("Starting the login…")
            color: Theme.secondaryText
        }
    }

    Repeater {
        model: view.login?.steps ?? []

        delegate: ColumnLayout {
            id: step

            required property loginStep modelData

            Layout.fillWidth: true
            spacing: 6

            Label {
                Layout.fillWidth: true
                text: step.modelData.text
                textFormat: Text.PlainText
                color: Theme.text
                wrapMode: Text.Wrap
            }

            // The whole link shows before it opens, since it came from the runner.
            TextEdit {
                Layout.fillWidth: true
                visible: step.modelData.url !== ""
                text: step.modelData.url
                textFormat: TextEdit.PlainText
                readOnly: true
                selectByMouse: true
                wrapMode: TextEdit.WrapAnywhere
                color: Theme.secondaryText
                selectionColor: Theme.selection
                selectedTextColor: Theme.text
                font.family: "monospace"
            }

            Button {
                visible: step.modelData.url !== ""
                text: qsTr("Open in Browser")
                onClicked: Qt.openUrlExternally(step.modelData.url)
            }
        }
    }

    TextField {
        id: codeField

        Layout.fillWidth: true
        visible: view.expectsInput
        placeholderText: qsTr("Code")
        onAccepted: view.send()
    }

    Label {
        visible: view.loginState === LineLogin.Succeeded || view.loginState === LineLogin.Cancelled
        text: view.loginState === LineLogin.Succeeded ? qsTr("Logged in.") : qsTr("The login was cancelled.")
        color: view.loginState === LineLogin.Succeeded ? Theme.green : Theme.secondaryText
    }

    FailureLabel {
        text: view.login?.failure ?? ""
    }

    RowLayout {
        Layout.fillWidth: true
        spacing: 8

        Item {
            Layout.fillWidth: true
        }

        Button {
            id: endButton

            text: view.loginState === LineLogin.Running ? qsTr("Cancel") : qsTr("Done")
            highlighted: view.loginState !== LineLogin.Running
            onClicked: view.link.endLogin()
        }

        Button {
            visible: view.expectsInput
            enabled: codeField.text.trim() !== ""
            text: qsTr("Send")
            highlighted: true
            onClicked: view.send()
        }
    }
}
