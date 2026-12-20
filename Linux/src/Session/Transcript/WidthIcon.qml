pragma ComponentBehavior: Bound

import QtQuick

import Trestle

// One of a conversation's widths, drawn as a page with lines that wide.
Rectangle {
    id: sheet

    required property string choice
    property color tint: Theme.secondaryText
    readonly property var fractions: ({
            narrow: 0.3,
            medium: 0.55,
            wide: 0.78,
            full: 1
        })

    implicitWidth: 18
    implicitHeight: 14
    radius: 2
    color: "transparent"
    border.color: tint

    Repeater {
        model: 3

        delegate: Rectangle {
            required property int index

            x: (sheet.width - width) / 2
            y: 3 + index * 3
            width: (sheet.width - 6) * (sheet.fractions[sheet.choice] ?? 1)
            height: 1
            color: sheet.tint
        }
    }
}
