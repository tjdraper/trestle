import QtQuick
import QtQuick.Controls

import Trestle

// The size of every session's text, with − and + beside it, and the number typed in to choose any size
// in range.
Row {
    id: control

    required property SessionSettings settings

    spacing: 2

    SymbolButton {
        width: 24
        height: 24
        text: qsTr("Smaller text")
        shortcutText: "Ctrl+-"
        symbol: "minus"
        enabled: control.settings.textSize > control.settings.smallestTextSize
        onClicked: control.settings.textSize -= 1
    }

    TextField {
        id: field

        function commit() {
            const typed = parseInt(text);
            if (!isNaN(typed)) {
                control.settings.textSize = typed;
            }
            text = control.settings.textSize;
        }

        width: 34
        height: 24
        padding: 2
        text: control.settings.textSize
        horizontalAlignment: TextInput.AlignHCenter
        color: Theme.text
        selectionColor: Theme.accent
        selectedTextColor: Theme.accentText
        Accessible.name: qsTr("Text size")
        onAccepted: commit()
        onActiveFocusChanged: {
            if (!activeFocus) {
                commit();
            }
        }
        ToolTip.text: qsTr("Text size, from %1 to %2").arg(control.settings.smallestTextSize).arg(control.settings.biggestTextSize)
        ToolTip.visible: hovered && !activeFocus
        ToolTip.delay: 600

        background: Rectangle {
            radius: Math.min(5, Theme.radius)
            color: Theme.content
            border.color: field.activeFocus ? Theme.accent : Theme.separator
        }

        Connections {
            target: control.settings

            function onChanged() {
                field.text = control.settings.textSize;
            }
        }
    }

    SymbolButton {
        width: 24
        height: 24
        text: qsTr("Bigger text")
        shortcutText: "Ctrl+="
        symbol: "plus"
        enabled: control.settings.textSize < control.settings.biggestTextSize
        onClicked: control.settings.textSize += 1
    }
}
