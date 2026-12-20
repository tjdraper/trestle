import QtQuick
import QtQuick.Layouts

// Keeps native content, such as the bar and the prompt box, in line with the transcript's text, which
// has the same width, room beside it, and room for a scroll bar on each side.
Item {
    id: column

    // The conversation's width, or 0 for the whole window.
    required property int pixels
    readonly property int margins: 2 * (20 + 15)
    default property alias content: box.data
    property alias spacing: box.spacing

    implicitHeight: box.implicitHeight

    ColumnLayout {
        id: box

        anchors.horizontalCenter: parent.horizontalCenter
        width: Math.min(column.pixels > 0 ? column.pixels : Infinity, column.width - column.margins)
    }
}
