import QtQuick
import QtQuick.Controls

import Trestle

// A menu item that shows its action's shortcut at the right, which Qt Quick's menu items don't draw.
MenuItem {
    id: item

    // Such as a path that tells two projects of the same name apart.
    property string detail
    property int detailElide: Text.ElideLeft
    // Not `visible`, which is also false for every item while its menu is closed. A submenu with
    // nothing to choose between isn't offered.
    property bool isOffered: subMenu?.enabled ?? true
    readonly property string shortcutText: String(action?.shortcut ?? "")
    readonly property real indicatorPadding: checkable && indicator ? indicator.width + spacing : 0

    visible: isOffered
    height: isOffered ? implicitHeight : 0

    contentItem: Item {
        implicitWidth: item.indicatorPadding + title.implicitWidth + (trailing.text === "" ? 0 : 32 + Math.min(trailing.implicitWidth, 320))
        implicitHeight: title.implicitHeight

        Text {
            id: title

            x: item.indicatorPadding
            anchors.verticalCenter: parent.verticalCenter
            text: item.text
            textFormat: Text.PlainText
            font: item.font
            color: !item.enabled ? Theme.tertiaryText : item.highlighted ? Theme.accentText : Theme.text
        }

        Text {
            id: trailing

            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            width: Math.min(implicitWidth, 320)
            text: item.detail !== "" ? item.detail : item.shortcutText
            textFormat: Text.PlainText
            font: item.font
            color: !item.enabled ? Theme.tertiaryText : item.highlighted ? Theme.accentText : Theme.secondaryText
            elide: item.detailElide
        }
    }
}
