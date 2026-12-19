import QtQuick
import QtQuick.Controls

import Trestle

// A toolbar button that's a symbol alone, with its name and shortcut in a tooltip.
AbstractButton {
    id: button

    required property string symbol
    property string shortcutText
    property bool isOn: false

    implicitWidth: 32
    implicitHeight: 30
    focusPolicy: Qt.TabFocus
    Accessible.name: text

    ToolTip.text: shortcutText === "" ? text : qsTr("%1 (%2)").arg(text).arg(shortcutText)
    ToolTip.visible: hovered && !down
    ToolTip.delay: 600

    background: Rectangle {
        radius: Math.min(6, Theme.radius)
        color: Theme.fill
        visible: button.hovered || button.visualFocus || button.isOn
        border.width: button.visualFocus ? 1 : 0
        border.color: Theme.accent
    }

    contentItem: Item {
        SymbolIcon {
            anchors.centerIn: parent
            name: button.symbol
            tint: !button.enabled ? Theme.tertiaryText : button.isOn ? Theme.accent : Theme.text
        }
    }
}
