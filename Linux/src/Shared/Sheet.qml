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
    // Text colors are set a group at a time, since `palette.text` alone would replace the disabled one.
    palette.active.windowText: Theme.text
    palette.inactive.windowText: Theme.text
    palette.disabled.windowText: Theme.tertiaryText
    palette.base: Theme.content
    palette.active.text: Theme.text
    palette.inactive.text: Theme.text
    palette.disabled.text: Theme.tertiaryText
    palette.button: Theme.fill
    palette.active.buttonText: Theme.text
    palette.inactive.buttonText: Theme.text
    palette.disabled.buttonText: Theme.tertiaryText
    palette.highlight: Theme.accent
    palette.highlightedText: Theme.accentText
    palette.placeholderText: Theme.tertiaryText

    background: Rectangle {
        color: Theme.window
        border.color: Theme.separator
        radius: Theme.radius
    }
}
