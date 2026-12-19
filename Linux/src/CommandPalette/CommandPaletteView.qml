pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// The palette over its window, near the top like a sheet: a search field over the results. It goes away
// as soon as a click lands outside it, as a menu does. Its rows draw their own highlight, since the
// search field keeps the keyboard while the arrows move the selection.
Popup {
    id: paletteView

    required property CommandPalette presenter
    required property AppMenuBar menuBar
    // Below the tab bar.
    required property real top
    readonly property int rowHeight: 30
    readonly property int visibleRowLimit: 10
    // As the menus had them when the palette opened, before it took the keyboard.
    property var commands: []

    // Opening it again while it's open closes it.
    function toggle() {
        if (opened) {
            close();
            return;
        }
        commands = menuBar.commands();
        presenter.begin(commands);
        open();
    }

    function choose() {
        const index = presenter.choose();
        const command = index < 0 ? null : commands[index].action as Action;
        close();
        // A command acts on the window the palette was over, so that has the keyboard again first.
        Qt.callLater(() => command?.trigger());
    }

    parent: Overlay.overlay
    x: Math.round((parent.width - width) / 2)
    y: top + 12
    width: Math.min(600, parent.width - 40)
    padding: 0
    modal: false
    focus: true
    closePolicy: Popup.CloseOnPressOutside

    palette.window: Theme.window
    palette.windowText: Theme.text
    palette.base: Theme.content
    palette.text: Theme.text
    palette.highlight: Theme.accent
    palette.highlightedText: Theme.accentText
    palette.placeholderText: Theme.tertiaryText

    background: Rectangle {
        color: Theme.window
        border.color: Theme.separator
        radius: Theme.radius
    }

    onOpened: field.forceActiveFocus()

    Connections {
        target: paletteView.presenter

        function onSelectionChanged() {
            results.positionViewAtIndex(paletteView.presenter.selectedIndex, ListView.Contain);
        }
    }

    contentItem: ColumnLayout {
        spacing: 0

        TextField {
            id: field

            Layout.fillWidth: true
            leftPadding: 16
            rightPadding: 16
            topPadding: 12
            bottomPadding: 12
            font.pointSize: Application.font.pointSize * 1.2
            text: paletteView.presenter.query
            placeholderText: qsTr("Search Commands, Tabs, and Sessions")
            color: Theme.text
            placeholderTextColor: Theme.tertiaryText
            selectionColor: Theme.selection
            selectedTextColor: Theme.text
            background: null
            onTextEdited: paletteView.presenter.query = text

            // While an input method is composing text, the arrows pick candidates and Return commits.
            Keys.onPressed: event => {
                if (inputMethodComposing || (event.modifiers & ~Qt.KeypadModifier) !== Qt.NoModifier) {
                    return;
                }
                switch (event.key) {
                case Qt.Key_Up:
                    paletteView.presenter.moveSelection(-1);
                    break;
                case Qt.Key_Down:
                    paletteView.presenter.moveSelection(1);
                    break;
                case Qt.Key_Return:
                case Qt.Key_Enter:
                    paletteView.choose();
                    break;
                case Qt.Key_Escape:
                    paletteView.close();
                    break;
                default:
                    return;
                }
                event.accepted = true;
            }
        }

        Rectangle {
            Layout.fillWidth: true
            implicitHeight: 1
            color: Theme.separator
        }

        Label {
            Layout.fillWidth: true
            Layout.preferredHeight: paletteView.rowHeight + 12
            visible: results.count === 0
            horizontalAlignment: Text.AlignHCenter
            verticalAlignment: Text.AlignVCenter
            color: Theme.secondaryText
            text: qsTr("No Matches")
        }

        ListView {
            id: results

            Layout.fillWidth: true
            Layout.preferredHeight: Math.min(count, paletteView.visibleRowLimit) * paletteView.rowHeight + 12
            visible: count > 0
            clip: true
            topMargin: 6
            bottomMargin: 6
            boundsBehavior: Flickable.StopAtBounds
            model: paletteView.presenter
            ScrollBar.vertical: ScrollBar {}

            delegate: Item {
                id: row

                required property int index
                required property string title
                required property string detail
                required property string shortcut
                readonly property bool isSelected: index === paletteView.presenter.selectedIndex

                width: ListView.view.width
                height: paletteView.rowHeight
                Accessible.role: Accessible.ListItem
                Accessible.name: title
                Accessible.selected: isSelected

                Rectangle {
                    anchors.fill: parent
                    anchors.leftMargin: 6
                    anchors.rightMargin: 6
                    radius: Math.min(6, Theme.radius)
                    color: Theme.accent
                    visible: row.isSelected
                }

                RowLayout {
                    anchors.fill: parent
                    anchors.leftMargin: 16
                    anchors.rightMargin: 16
                    spacing: 8

                    Label {
                        Layout.maximumWidth: row.width * 0.6
                        text: row.title
                        textFormat: Text.PlainText
                        color: row.isSelected ? Theme.accentText : Theme.text
                        elide: Text.ElideRight
                    }

                    Label {
                        Layout.fillWidth: true
                        text: row.detail
                        textFormat: Text.PlainText
                        color: row.isSelected ? Theme.accentText : Theme.secondaryText
                        elide: Text.ElideRight
                    }

                    Label {
                        visible: row.shortcut !== ""
                        text: row.shortcut
                        color: row.isSelected ? Theme.accentText : Theme.secondaryText
                    }
                }

                TapHandler {
                    onTapped: {
                        paletteView.presenter.selectedIndex = row.index;
                        paletteView.choose();
                    }
                }
            }
        }
    }
}
