pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// Every notice, the latest first, each in full with its buttons, below the notices button.
Popup {
    id: panel

    required property list<notice> notices
    // How the last button failed, when it did.
    property string failure: ""

    signal performed(noticeAction action)

    width: 380
    height: Math.min(520, scroll.contentHeight + topPadding + bottomPadding)
    padding: 14
    margins: 8
    closePolicy: Popup.CloseOnEscape | Popup.CloseOnPressOutsideParent

    // A popup takes the roles its window doesn't set itself from Qt Quick's light system palette,
    // not from the app's, so its controls would stay light in a dark theme.
    palette.window: Theme.window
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

    background: Rectangle {
        color: Theme.window
        border.color: Theme.separator
        radius: Theme.radius
    }

    contentItem: ScrollView {
        id: scroll

        contentWidth: availableWidth
        contentHeight: list.implicitHeight

        ColumnLayout {
            id: list

            width: scroll.availableWidth
            spacing: 10

            Label {
                text: qsTr("Notices")
                color: Theme.text
                font.bold: true
            }

            Label {
                visible: panel.notices.length === 0
                text: qsTr("Nothing needs attention.")
                color: Theme.secondaryText
            }

            FailureLabel {
                text: panel.failure
            }

            Repeater {
                model: panel.notices

                delegate: NoticeCard {
                    required property notice modelData

                    Layout.fillWidth: true
                    notice: modelData
                    onPerformed: action => panel.performed(action)
                }
            }
        }
    }
}
