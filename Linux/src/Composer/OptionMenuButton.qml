pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// The session's mode, model, or effort: its current value, and a menu of the others above it.
AbstractButton {
    id: button

    required property optionMenu menu
    required property Composer composer

    padding: 5
    leftPadding: 7
    rightPadding: 7
    visible: menu.isOffered
    text: menu.currentName
    focusPolicy: Qt.TabFocus
    Accessible.name: qsTr("%1: %2").arg(menu.title).arg(text)
    Accessible.role: Accessible.ButtonMenu
    ToolTip.text: menu.title
    ToolTip.visible: hovered && !choices.visible
    ToolTip.delay: 600
    onClicked: choices.toggle()

    background: Rectangle {
        radius: Math.min(6, Theme.radius)
        color: button.hovered || button.visualFocus || choices.visible ? Theme.fill : "transparent"
    }

    contentItem: RowLayout {
        spacing: 4

        Label {
            Layout.fillWidth: true
            text: button.text
            textFormat: Text.PlainText
            color: Theme.secondaryText
            elide: Text.ElideRight
        }

        SymbolIcon {
            Layout.preferredWidth: 10
            Layout.preferredHeight: 10
            name: "disclose"
            strokeWidth: 2
        }
    }

    ButtonMenu {
        id: choices

        y: -height - 4

        Instantiator {
            model: button.menu.choices

            delegate: CommandItem {
                required property optionMenuChoice modelData

                text: modelData.name
                detail: modelData.description
                detailElide: Text.ElideRight
                checkable: true
                checked: modelData.value === button.menu.current
                onTriggered: {
                    // The session says when it changed, not the click.
                    checked = Qt.binding(() => modelData.value === button.menu.current);
                    button.composer.choose(button.menu.configId, modelData.value);
                }
            }

            onObjectAdded: (index, object) => choices.insertItem(index, object as CommandItem)
            onObjectRemoved: (index, object) => choices.removeItem(object as CommandItem)
        }
    }
}
