import QtQuick
import QtQuick.Controls

import Trestle

// Send, or Stop while a turn runs and there's nothing to send. It spins while a prompt is on its way, and
// takes the accent color only when pressing it would send. While sending would turn down a waiting request
// or form, it takes the note's symbol and red.
AbstractButton {
    id: button

    required property Composer composer
    readonly property bool setsAside: composer.setAsideNote !== ""
    readonly property bool isLit: Window.active && (composer.stops || composer.canSend)
    readonly property color fill: !isLit ? Theme.fill : setsAside && !composer.stops ? Theme.red : Theme.accent

    implicitWidth: 28
    implicitHeight: 28
    enabled: composer.stops || composer.canSend
    focusPolicy: Qt.TabFocus
    text: composer.stops ? qsTr("Stop") : qsTr("Send")
    Accessible.name: text
    ToolTip.text: composer.isSending ? qsTr("Sending") : composer.stops ? qsTr("Stop the turn (Ctrl+.)") : composer.sendHelp
    ToolTip.visible: hover.hovered
    ToolTip.delay: 600
    onClicked: composer.stops ? composer.stopTurn() : composer.send()

    HoverHandler {
        id: hover
    }

    background: Rectangle {
        visible: !button.composer.isSending
        radius: width / 2
        color: button.fill
        border.width: button.visualFocus ? 2 : 0
        border.color: Theme.text
        opacity: button.down ? 0.8 : 1
    }

    contentItem: Item {
        SymbolIcon {
            anchors.centerIn: parent
            visible: !button.composer.isSending
            name: button.composer.stops ? "stop" : button.setsAside ? "instead" : "up"
            tint: !button.isLit ? Theme.tertiaryText : button.setsAside && !button.composer.stops ? Theme.content : Theme.accentText
        }

        BusyIndicator {
            anchors.centerIn: parent
            width: 24
            height: 24
            running: button.composer.isSending
        }
    }
}
