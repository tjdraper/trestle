import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// A row's title, and an explanation under it in secondary text. Both can hold a runner's words, so
// they're never read as markup.
ColumnLayout {
    property alias first: firstLabel.text
    property alias second: secondLabel.text
    property alias secondColor: secondLabel.color

    Layout.fillWidth: true
    spacing: 2

    Label {
        id: firstLabel

        Layout.fillWidth: true
        color: Theme.text
        textFormat: Text.PlainText
        wrapMode: Text.Wrap
    }

    Label {
        id: secondLabel

        Layout.fillWidth: true
        visible: text !== ""
        color: Theme.secondaryText
        textFormat: Text.PlainText
        wrapMode: Text.Wrap
    }
}
