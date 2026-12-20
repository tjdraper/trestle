pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls

import Trestle

// Buttons for the Markdown that's awkward to type, above the composer's controls, shown while the
// formatting button beside + is on.
Row {
    id: bar

    // By their number in `MarkdownFormatting::Style`.
    readonly property var styles: [
        {
            symbol: "bold",
            title: qsTr("Bold (Ctrl+B)")
        },
        {
            symbol: "italic",
            title: qsTr("Italic (Ctrl+I)")
        },
        {
            symbol: "code",
            title: qsTr("Code (Ctrl+E)")
        },
        {
            symbol: "codeBlock",
            title: qsTr("Code Block")
        },
        {
            symbol: "bullets",
            title: qsTr("Bulleted List")
        },
        {
            symbol: "numbers",
            title: qsTr("Numbered List")
        },
        {
            symbol: "quote",
            title: qsTr("Quote")
        },
        {
            symbol: "link",
            title: qsTr("Link")
        }
    ]

    signal chosen(int style)

    spacing: 2

    Repeater {
        model: bar.styles

        delegate: AbstractButton {
            id: button

            required property int index
            required property var modelData

            width: 26
            height: 24
            focusPolicy: Qt.NoFocus
            Accessible.name: modelData.title
            ToolTip.text: modelData.title
            ToolTip.visible: hovered
            ToolTip.delay: 600
            onClicked: bar.chosen(index)

            background: Rectangle {
                radius: Math.min(5, Theme.radius)
                color: button.hovered ? Theme.fill : "transparent"
            }

            contentItem: Item {
                SymbolIcon {
                    anchors.centerIn: parent
                    name: button.modelData.symbol
                    strokeWidth: button.modelData.symbol === "bold" ? 2 : 1.3
                    tint: button.enabled ? Theme.secondaryText : Theme.tertiaryText
                }
            }
        }
    }
}
