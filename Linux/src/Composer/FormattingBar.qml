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
            glyph: "B",
            title: qsTr("Bold (Ctrl+B)")
        },
        {
            glyph: "I",
            title: qsTr("Italic (Ctrl+I)")
        },
        {
            glyph: "`a`",
            title: qsTr("Code (Ctrl+E)")
        },
        {
            glyph: "{ }",
            title: qsTr("Code Block")
        },
        {
            glyph: "•",
            title: qsTr("Bulleted List")
        },
        {
            glyph: "1.",
            title: qsTr("Numbered List")
        },
        {
            glyph: "❝",
            title: qsTr("Quote")
        },
        {
            glyph: "[ ]",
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

            width: 30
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

            contentItem: Label {
                text: button.modelData.glyph
                textFormat: Text.PlainText
                color: Theme.secondaryText
                font.bold: button.index === 0
                font.italic: button.index === 1
                horizontalAlignment: Text.AlignHCenter
                verticalAlignment: Text.AlignVCenter
            }
        }
    }
}
