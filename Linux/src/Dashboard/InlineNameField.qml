import QtQuick
import QtQuick.Controls

import Trestle

// A name edited where it shows, as a file manager renames: Return or clicking away keeps it, and
// Escape puts it back.
TextField {
    id: field

    required property string initial
    property bool hasEnded: false

    signal kept(name: string)
    signal cancelled

    function end(keeping: bool) {
        if (hasEnded) {
            return;
        }
        hasEnded = true;
        if (keeping) {
            kept(text);
        } else {
            cancelled();
        }
    }

    color: Theme.text
    selectionColor: Theme.accent
    selectedTextColor: Theme.accentText
    Accessible.name: qsTr("Title")
    Keys.onEscapePressed: end(false)
    onAccepted: end(true)
    onActiveFocusChanged: {
        if (!activeFocus) {
            end(true);
        }
    }
    Component.onCompleted: {
        text = initial;
        forceActiveFocus();
        selectAll();
    }

    background: Rectangle {
        color: Theme.content
        border.color: Theme.accent
        radius: Math.min(4, Theme.radius)
    }
}
