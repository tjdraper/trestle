import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// A heading, its rows in a box, and a note under it, as a grouped form's section on the Mac.
ColumnLayout {
    property alias heading: headingLabel.text
    property alias footnote: footnoteLabel.text
    default property alias rows: box.data

    Layout.fillWidth: true
    spacing: 6

    Label {
        id: headingLabel

        visible: text !== ""
        color: Theme.text
        font.bold: true
    }

    Rectangle {
        Layout.fillWidth: true
        implicitHeight: box.implicitHeight + 24
        color: Theme.content
        border.color: Theme.separator
        radius: Math.min(6, Theme.radius)

        ColumnLayout {
            id: box

            anchors.left: parent.left
            anchors.right: parent.right
            anchors.top: parent.top
            anchors.margins: 12
            spacing: 10
        }
    }

    Label {
        id: footnoteLabel

        Layout.fillWidth: true
        visible: text !== ""
        color: Theme.secondaryText
        wrapMode: Text.Wrap
    }
}
