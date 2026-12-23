import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// A row in one of a new session's lists. Its text can be a runner's, so it's never read as markup.
Rectangle {
    id: row

    required property string title
    required property string symbol
    property string detail
    property bool canUse: true
    property bool isSelected: false
    property bool isHighlighted: false

    signal used

    implicitHeight: Math.max(28, words.implicitHeight + 10)
    color: isSelected ? Qt.alpha(Theme.accent, isHighlighted ? 0.35 : 0.18) : isHighlighted ? Qt.alpha(Theme.text, 0.12) : "transparent"
    radius: Math.min(6, Theme.radius)
    Accessible.role: Accessible.ListItem
    Accessible.name: title
    Accessible.description: detail
    Accessible.selected: isSelected
    Accessible.onPressAction: used()

    ToolTip.text: detail || title
    ToolTip.visible: hover.hovered
    ToolTip.delay: 600

    RowLayout {
        id: words

        anchors.left: parent.left
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        anchors.leftMargin: 8
        anchors.rightMargin: 8
        spacing: 8

        SymbolIcon {
            name: row.symbol
            tint: row.canUse ? Theme.accent : Theme.tertiaryText
        }

        ColumnLayout {
            Layout.fillWidth: true
            spacing: 1

            Label {
                Layout.fillWidth: true
                text: row.title
                textFormat: Text.PlainText
                color: row.canUse ? Theme.text : Theme.tertiaryText
                elide: Text.ElideMiddle
            }

            Label {
                Layout.fillWidth: true
                visible: text !== ""
                text: row.detail
                textFormat: Text.PlainText
                color: Theme.secondaryText
                font.pointSize: Application.font.pointSize * 0.85
                // A path is known by its ends, but a reason has to be read whole.
                elide: row.canUse ? Text.ElideMiddle : Text.ElideNone
                wrapMode: row.canUse ? Text.NoWrap : Text.Wrap
            }
        }

        SymbolIcon {
            visible: row.isSelected
            name: "check"
            tint: Theme.accent
            strokeWidth: 1.8
        }
    }

    HoverHandler {
        id: hover
    }

    TapHandler {
        enabled: row.canUse
        onTapped: row.used()
    }
}
