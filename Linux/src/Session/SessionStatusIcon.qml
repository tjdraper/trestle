import QtQuick

import Trestle

// A session's status as a symbol in its color, or nothing when it has none.
SymbolIcon {
    id: icon

    required property sessionStatus status
    // For a row whose background would hide the color.
    property color overrideTint: "transparent"
    readonly property color statusColor: {
        switch (status.symbol) {
        case "working":
            return Theme.blue;
        case "hand":
            return Theme.orange;
        case "warning":
            return Theme.red;
        case "dot":
            return Theme.accent;
        default:
            return Theme.secondaryText;
        }
    }

    visible: status.symbol !== ""
    name: status.symbol
    tint: overrideTint.a > 0 ? overrideTint : statusColor
    implicitWidth: 13
    implicitHeight: 13
    Accessible.role: Accessible.Indicator
    Accessible.name: status.title
}
