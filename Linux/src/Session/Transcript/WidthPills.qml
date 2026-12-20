pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls

import Trestle

// How wide a conversation runs, one click to change, each drawn as a page with lines that wide.
Row {
    id: pills

    required property string current

    signal chosen(string width)

    spacing: 1

    Repeater {
        model: SessionWidths.choices

        delegate: AbstractButton {
            id: pill

            required property string modelData
            readonly property bool isCurrent: pills.current === modelData
            readonly property color tint: isCurrent ? Theme.accent : Theme.secondaryText

            width: 28
            height: 24
            focusPolicy: Qt.TabFocus
            Accessible.name: SessionWidths.titles[modelData]
            Accessible.role: Accessible.RadioButton
            Accessible.checked: isCurrent
            ToolTip.text: SessionWidths.titles[modelData]
            ToolTip.visible: hovered
            ToolTip.delay: 600
            onClicked: pills.chosen(modelData)

            background: Rectangle {
                radius: Math.min(5, Theme.radius)
                color: pill.isCurrent || pill.hovered || pill.visualFocus ? Theme.fill : "transparent"
            }

            contentItem: Item {
                WidthIcon {
                    anchors.centerIn: parent
                    choice: pill.modelData
                    tint: pill.tint
                }
            }
        }
    }
}
