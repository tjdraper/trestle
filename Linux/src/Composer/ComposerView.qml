pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// The prompt box, as wide as the conversation: attachments, the text, then a row with the session's mode,
// context, model, effort, and send. Under it, where the session runs.
SessionColumn {
    id: view

    required property Composer composer
    required property SessionSettings settings
    required property TabWindow window
    // Whether its shortcuts work, which only the tab in front takes.
    required property bool isFront
    property alias promptEditor: editor

    function format(style: int) {
        composer.format(style, editor.textArea.selectionStart, editor.textArea.selectionEnd);
    }

    function focusEditor() {
        editor.focusEditor();
    }

    spacing: 6

    Repeater {
        model: ["Ctrl+B", "Ctrl+I", "Ctrl+E"]

        delegate: Item {
            id: formatting

            required property int index
            required property string modelData

            visible: false

            Shortcut {
                sequence: formatting.modelData
                enabled: view.isFront && !view.composer.isHeld
                onActivated: view.format(formatting.index)
            }
        }
    }

    Connections {
        target: view.composer

        function onConfirmationNeeded(title: string, message: string, action: string) {
            if (view.visible) {
                view.window.present(confirmation, {
                    message: title,
                    informative: message,
                    confirm: action
                });
            }
        }
    }

    Component {
        id: confirmation

        Alert {
            onConfirmed: view.composer.confirmChoice()
        }
    }

    Rectangle {
        id: box

        Layout.fillWidth: true
        Layout.topMargin: 4
        implicitHeight: inside.implicitHeight + 20
        color: Theme.content
        border.color: editor.textArea.activeFocus ? Theme.accent : Theme.separator
        radius: Math.min(12, Theme.radius)

        TapHandler {
            onTapped: editor.focusEditor()
        }

        CompletionList {
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.bottom: parent.top
            anchors.bottomMargin: 6
            completer: view.composer.completer
        }

        ColumnLayout {
            id: inside

            anchors.left: parent.left
            anchors.right: parent.right
            anchors.top: parent.top
            anchors.leftMargin: 14
            anchors.rightMargin: 8
            anchors.topMargin: 12
            spacing: 8

            AttachmentChips {
                Layout.fillWidth: true
                visible: view.composer.hasAttachments
                composer: view.composer
            }

            PromptEditor {
                id: editor

                Layout.fillWidth: true
                Layout.leftMargin: -boxInset
                Layout.rightMargin: 6 - boxInset
                composer: view.composer
                textSize: view.settings.textSize
                usesSmartPunctuation: view.settings.usesSmartPunctuation
            }

            FormattingBar {
                // In line with the buttons under it.
                Layout.leftMargin: -6
                visible: view.settings.showsFormatting
                enabled: !view.composer.isHeld
                onChosen: style => view.format(style)
            }

            RowLayout {
                Layout.fillWidth: true
                Layout.leftMargin: -6
                spacing: 2

                SymbolButton {
                    Layout.preferredWidth: 26
                    Layout.preferredHeight: 26
                    text: qsTr("Attach Files")
                    symbol: "plus"
                    enabled: !view.composer.isHeld
                    onClicked: view.composer.chooseFiles(view.window)
                }

                SymbolButton {
                    Layout.preferredWidth: 26
                    Layout.preferredHeight: 26
                    text: view.settings.showsFormatting ? qsTr("Hide Formatting") : qsTr("Show Formatting")
                    symbol: "letters"
                    isOn: view.settings.showsFormatting
                    onClicked: view.settings.showsFormatting = !view.settings.showsFormatting
                }

                OptionMenuButton {
                    menu: view.composer.mode
                    composer: view.composer
                }

                ContextRing {
                    composer: view.composer
                }

                Item {
                    Layout.fillWidth: true
                }

                OptionMenuButton {
                    menu: view.composer.model
                    composer: view.composer
                }

                OptionMenuButton {
                    menu: view.composer.effort
                    composer: view.composer
                }

                SendButton {
                    Layout.leftMargin: 4
                    composer: view.composer
                }
            }
        }
    }

    RowLayout {
        Layout.fillWidth: true
        Layout.leftMargin: 4
        visible: view.composer.setAsideNote !== ""
        spacing: 6

        SymbolIcon {
            name: "instead"
            tint: Theme.red
        }

        Label {
            Layout.fillWidth: true
            text: view.composer.setAsideNote
            color: Theme.text
            wrapMode: Text.Wrap
        }
    }

    RowLayout {
        Layout.fillWidth: true
        Layout.leftMargin: 4
        Layout.rightMargin: 4
        Layout.bottomMargin: 10
        spacing: 12

        SessionPlace {
            Layout.fillWidth: true
            runner: view.composer.runnerName
            path: view.composer.folder
        }

        Label {
            visible: text !== ""
            text: view.composer.queuedNote
            color: Theme.secondaryText
        }
    }

    FailureLabel {
        Layout.leftMargin: 4
        Layout.bottomMargin: 10
        text: view.composer.failure
    }
}
