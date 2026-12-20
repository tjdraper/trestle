pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// A permission request: the tool call in full, and a button per option. The title and the options' names
// are the agent's words (spec §10), so the command and paths show beside them.
ColumnLayout {
    id: view

    required property SessionBar bar
    // Whether Return and Escape answer, which only the tab in front takes.
    required property bool isFront

    spacing: 8

    RowLayout {
        Layout.fillWidth: true
        spacing: 10

        SymbolIcon {
            Layout.alignment: Qt.AlignTop
            name: "hand"
            tint: Theme.orange
        }

        TwoLines {
            first: qsTr("The agent asks permission")
            second: view.bar.title
        }
    }

    ScrollView {
        id: scroll

        Layout.fillWidth: true
        Layout.preferredHeight: Math.min(words.implicitHeight, 160)
        visible: view.bar.input !== ""
        contentWidth: availableWidth
        ScrollBar.vertical.policy: words.implicitHeight > 160 ? ScrollBar.AlwaysOn : ScrollBar.AsNeeded

        TextArea {
            id: words

            width: scroll.availableWidth
            text: view.bar.input
            textFormat: TextEdit.PlainText
            readOnly: true
            selectByMouse: true
            wrapMode: TextEdit.Wrap
            font.family: "monospace"
            color: Theme.text
            selectionColor: Theme.accent
            selectedTextColor: Theme.accentText

            background: Rectangle {
                color: Theme.content
                border.color: Theme.separator
                radius: Math.min(6, Theme.radius)
            }
        }
    }

    Repeater {
        model: view.bar.paths

        delegate: Label {
            required property string modelData

            Layout.fillWidth: true
            text: modelData
            textFormat: Text.PlainText
            font.family: "monospace"
            color: Theme.text
            wrapMode: Text.WrapAnywhere
        }
    }

    Flow {
        Layout.fillWidth: true
        layoutDirection: Qt.RightToLeft
        spacing: 8

        Repeater {
            // Laid out from the right, so the first option would otherwise be the last.
            model: [...view.bar.options].reverse()

            delegate: Button {
                id: option

                required property permissionOption modelData

                text: modelData.name
                highlighted: modelData.isDefault
                onClicked: view.bar.answerPermission(modelData.optionId)

                Shortcut {
                    sequences: option.modelData.isDefault ? ["Return", "Enter"] : option.modelData.isCancel ? ["Escape"] : []
                    enabled: view.isFront && (option.modelData.isDefault || option.modelData.isCancel)
                    onActivated: view.bar.answerPermission(option.modelData.optionId)
                }
            }
        }
    }
}
