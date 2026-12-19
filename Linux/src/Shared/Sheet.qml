import QtQuick
import QtQuick.Controls

import Trestle

// A sheet inside the window it's asked from. A window of its own isn't kept above its parent by
// Hyprland, so one shown as another window comes forward would end up behind it.
Dialog {
    anchors.centerIn: parent
    width: Math.min(480, parent ? parent.width - 40 : 480)
    padding: 20
    modal: true
    closePolicy: Popup.CloseOnEscape

    // A popup takes the roles its window doesn't set itself from Qt Quick's light system palette,
    // not from the app's, so its controls would stay light in a dark theme.
    palette.window: Theme.window
    palette.windowText: Theme.text
    palette.base: Theme.content
    palette.text: Theme.text
    palette.button: Theme.fill
    palette.buttonText: Theme.text
    palette.highlight: Theme.accent
    palette.highlightedText: Theme.accentText
    palette.placeholderText: Theme.tertiaryText

    background: Rectangle {
        color: Theme.window
        border.color: Theme.separator
        radius: Theme.radius
    }
}
