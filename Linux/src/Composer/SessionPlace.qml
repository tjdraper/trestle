import QtQuick
import QtQuick.Controls

import Trestle

// Where the session runs: the runner's name and the folder's full path, since sessions run on many
// computers. When space is short the path loses whole folders from the left, so the folder's own name
// stays.
Item {
    id: place

    required property string runner
    required property string path

    // The path, or as much of its end as fits.
    function fitted(room: real): string {
        const parts = path.split("/");
        for (let dropped = 0; dropped < parts.length - 1; ++dropped) {
            const shortened = dropped === 0 ? path : "…/" + parts.slice(dropped + 1).join("/");
            if (metrics.advanceWidth(shortened) <= room) {
                return shortened;
            }
        }
        return parts[parts.length - 1];
    }

    implicitHeight: name.implicitHeight

    FontMetrics {
        id: metrics
    }

    HoverHandler {
        id: hover
    }

    Label {
        id: name

        text: place.runner
        textFormat: Text.PlainText
        color: Theme.secondaryText
        font.bold: true
    }

    Label {
        anchors.left: name.right
        anchors.leftMargin: 6
        anchors.right: parent.right
        text: place.fitted(width)
        textFormat: Text.PlainText
        color: Theme.secondaryText
        elide: Text.ElideLeft
        ToolTip.text: place.path
        ToolTip.visible: hover.hovered && text !== place.path
        ToolTip.delay: 600
    }
}
