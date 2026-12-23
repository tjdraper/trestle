import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// One of a new session's lists under its heading, in a border and at a set height.
ColumnLayout {
    id: section

    required property string title
    required property real listHeight
    default property alias content: box.data

    spacing: 6
    Accessible.role: Accessible.Grouping
    Accessible.name: title

    Label {
        Layout.fillWidth: true
        Layout.leftMargin: 4
        text: section.title
        color: Theme.secondaryText
        font.bold: true
    }

    Rectangle {
        id: box

        Layout.fillWidth: true
        Layout.preferredHeight: section.listHeight
        color: Theme.content
        border.color: Theme.separator
        radius: Math.min(10, Theme.radius)
    }
}
