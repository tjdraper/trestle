pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls

import Trestle

// How wide a conversation runs, one click to change, each drawn as a page with lines that wide.
Row {
    id: pills

    required property string current
    readonly property var titles: ({
            narrow: qsTr("Narrow"),
            medium: qsTr("Medium"),
            wide: qsTr("Wide"),
            full: qsTr("Full Width")
        })
    readonly property var fractions: ({
            narrow: 0.3,
            medium: 0.55,
            wide: 0.78,
            full: 1
        })

    signal chosen(string width)

    spacing: 1

    Repeater {
        model: ["narrow", "medium", "wide", "full"]

        delegate: AbstractButton {
            id: pill

            required property string modelData
            readonly property bool isCurrent: pills.current === modelData
            readonly property color tint: isCurrent ? Theme.accent : Theme.secondaryText

            width: 28
            height: 24
            focusPolicy: Qt.TabFocus
            Accessible.name: pills.titles[modelData]
            Accessible.role: Accessible.RadioButton
            Accessible.checked: isCurrent
            ToolTip.text: pills.titles[modelData]
            ToolTip.visible: hovered
            ToolTip.delay: 600
            onClicked: pills.chosen(modelData)

            background: Rectangle {
                radius: Math.min(5, Theme.radius)
                color: pill.isCurrent || pill.hovered || pill.visualFocus ? Theme.fill : "transparent"
            }

            contentItem: Item {
                Rectangle {
                    id: sheet

                    anchors.centerIn: parent
                    width: 18
                    height: 14
                    radius: 2
                    color: "transparent"
                    border.color: pill.tint

                    Repeater {
                        model: 3

                        delegate: Rectangle {
                            required property int index

                            x: (sheet.width - width) / 2
                            y: 3 + index * 3
                            width: (sheet.width - 6) * pills.fractions[pill.modelData]
                            height: 1
                            color: pill.tint
                        }
                    }
                }
            }
        }
    }
}
