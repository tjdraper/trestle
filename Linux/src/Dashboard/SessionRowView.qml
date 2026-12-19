pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// A session in the dashboard: its title, where it runs, the words a search matched, and its status.
Item {
    id: row

    required property int index
    required property string key
    required property sessionRow value
    property bool isSelected: false
    property bool hasFocus: false
    property bool isRenaming: false
    readonly property bool isEmphasized: isSelected && hasFocus
    readonly property color titleColor: isEmphasized ? Theme.accentText : Theme.text
    readonly property color detailColor: isEmphasized ? Theme.accentText : Theme.secondaryText

    signal clicked(extending: bool, toggling: bool)
    signal opened
    signal menuRequested
    signal renamed(title: string)
    signal renamingCancelled

    implicitHeight: content.implicitHeight + 14
    Accessible.role: Accessible.ListItem
    Accessible.name: value.title
    Accessible.description: [value.status.title, value.location, value.time].filter(part => part !== "").join(", ")
    Accessible.selected: isSelected
    Accessible.onPressAction: row.clicked(false, false)

    Rectangle {
        anchors.fill: parent
        anchors.leftMargin: 8
        anchors.rightMargin: 8
        visible: row.isSelected
        radius: Math.min(6, Theme.radius)
        color: row.isEmphasized ? Theme.accent : Theme.selection
    }

    // Under the title's field, which takes its own clicks.
    MouseArea {
        anchors.fill: parent
        acceptedButtons: Qt.LeftButton | Qt.RightButton
        onClicked: mouse => {
            if (mouse.button === Qt.RightButton) {
                row.menuRequested();
            } else {
                row.clicked((mouse.modifiers & Qt.ShiftModifier) !== 0, (mouse.modifiers & Qt.ControlModifier) !== 0);
            }
        }
        onDoubleClicked: mouse => {
            if (mouse.button === Qt.LeftButton) {
                row.opened();
            }
        }
    }

    RowLayout {
        id: content

        anchors.left: parent.left
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        anchors.leftMargin: 18
        anchors.rightMargin: 18
        spacing: 12

        ColumnLayout {
            Layout.fillWidth: true
            spacing: 2

            RowLayout {
                Layout.fillWidth: true
                spacing: 5

                SymbolIcon {
                    Layout.preferredWidth: 12
                    Layout.preferredHeight: 12
                    visible: row.value.isPinned
                    name: "pin"
                    tint: row.detailColor
                    Accessible.role: Accessible.Indicator
                    Accessible.name: qsTr("Pinned")
                }

                Label {
                    Layout.fillWidth: true
                    visible: !row.isRenaming
                    text: row.value.title
                    textFormat: Text.PlainText
                    color: row.titleColor
                    elide: Text.ElideRight
                }

                Loader {
                    Layout.fillWidth: true
                    active: row.isRenaming
                    visible: active

                    sourceComponent: InlineNameField {
                        initial: row.value.title
                        onKept: name => row.renamed(name)
                        onCancelled: row.renamingCancelled()
                    }
                }
            }

            Label {
                Layout.fillWidth: true
                visible: row.value.snippet !== ""
                text: row.value.snippet
                textFormat: Text.StyledText
                color: row.detailColor
                elide: Text.ElideRight
                maximumLineCount: 2
                wrapMode: Text.Wrap
            }

            Label {
                Layout.fillWidth: true
                text: row.value.location
                textFormat: Text.PlainText
                color: row.detailColor
                font.pointSize: Application.font.pointSize * 0.9
                elide: Text.ElideRight
            }
        }

        ColumnLayout {
            Layout.alignment: Qt.AlignVCenter
            spacing: 2

            RowLayout {
                Layout.alignment: Qt.AlignRight
                visible: row.value.status.title !== ""
                spacing: 4

                SessionStatusIcon {
                    id: statusIcon

                    status: row.value.status
                    overrideTint: row.isEmphasized ? Theme.accentText : "transparent"
                }

                Label {
                    text: row.value.status.title
                    color: statusIcon.tint
                    font.pointSize: Application.font.pointSize * 0.9
                }
            }

            Label {
                Layout.alignment: Qt.AlignRight
                visible: text !== ""
                text: row.value.time
                color: row.detailColor
                font.pointSize: Application.font.pointSize * 0.9
            }
        }
    }
}
