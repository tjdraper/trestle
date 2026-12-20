pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls

import Trestle

// How wide a conversation runs, as one button with a menu, where the pills don't fit.
AbstractButton {
    id: button

    required property string current

    signal chosen(string width)

    implicitWidth: 42
    implicitHeight: 24
    focusPolicy: Qt.TabFocus
    Accessible.name: qsTr("Conversation Width: %1").arg(SessionWidths.titles[current])
    Accessible.role: Accessible.ButtonMenu
    ToolTip.text: qsTr("How wide the conversation runs in this window")
    ToolTip.visible: hovered && !choices.visible
    ToolTip.delay: 600
    onClicked: choices.toggle()

    background: Rectangle {
        radius: Math.min(5, Theme.radius)
        color: button.hovered || button.visualFocus || choices.visible ? Theme.fill : "transparent"
    }

    contentItem: Item {
        Row {
            anchors.centerIn: parent
            spacing: 4

            WidthIcon {
                choice: button.current
            }

            SymbolIcon {
                anchors.verticalCenter: parent.verticalCenter
                width: 10
                height: 10
                name: "disclose"
                strokeWidth: 2
            }
        }
    }

    ButtonMenu {
        id: choices

        y: button.height + 4
        margins: 4

        Instantiator {
            model: SessionWidths.choices

            delegate: CommandItem {
                required property string modelData

                text: SessionWidths.titles[modelData]
                checkable: true
                checked: modelData === button.current
                onTriggered: {
                    checked = Qt.binding(() => modelData === button.current);
                    button.chosen(modelData);
                }
            }

            onObjectAdded: (index, object) => choices.insertItem(index, object as CommandItem)
            onObjectRemoved: (index, object) => choices.removeItem(object as CommandItem)
        }
    }
}
