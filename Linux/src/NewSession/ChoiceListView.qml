pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// A list with a search field above it. The arrows highlight a row while the field keeps the keyboard, and
// Return chooses it.
ColumnLayout {
    id: view

    required property string prompt
    required property list<choice> choices
    required property string selected
    // What shows when there's nothing to choose from, before anything is typed.
    required property string emptyText
    // Sits beside the search field.
    default property alias accessory: searchRow.data

    signal chosen(key: string)

    function focusSearch() {
        field.forceActiveFocus();
    }

    function clearSearch() {
        search.query = "";
    }

    function show(key: string) {
        const index = search.rows.indexOf(key);
        if (index >= 0) {
            list.positionViewAtIndex(index, ListView.Contain);
        }
    }

    spacing: 0

    // Once the rows are laid out.
    Component.onCompleted: Qt.callLater(() => view.show(view.selected))

    ChoiceList {
        id: search

        choices: view.choices
        selected: view.selected
        onPicked: key => view.chosen(key)
        onHighlightedChanged: view.show(highlighted)
        onSelectedChanged: view.show(selected)
        onQueryChanged: {
            if (query === "") {
                view.show(selected);
            }
        }
    }

    RowLayout {
        id: searchRow

        Layout.fillWidth: true
        Layout.preferredHeight: 34
        Layout.leftMargin: 10
        Layout.rightMargin: 6
        spacing: 6

        SymbolIcon {
            name: "search"
        }

        TextField {
            id: field

            Layout.fillWidth: true
            leftPadding: 0
            rightPadding: 0
            text: search.query
            placeholderText: view.prompt
            placeholderTextColor: Theme.tertiaryText
            color: Theme.text
            selectionColor: Theme.selection
            selectedTextColor: Theme.text
            background: null
            Accessible.name: view.prompt
            onTextEdited: search.query = text

            // While an input method is composing text, the arrows pick candidates and Return commits.
            Keys.onPressed: event => {
                if (inputMethodComposing || (event.modifiers & ~Qt.KeypadModifier) !== Qt.NoModifier) {
                    return;
                }
                switch (event.key) {
                case Qt.Key_Up:
                    search.move(-1);
                    break;
                case Qt.Key_Down:
                    search.move(1);
                    break;
                case Qt.Key_Return:
                case Qt.Key_Enter:
                    search.pick(search.highlighted);
                    break;
                case Qt.Key_Escape:
                    if (search.query === "") {
                        return;
                    }
                    search.query = "";
                    break;
                default:
                    return;
                }
                event.accepted = true;
            }
        }

        SymbolButton {
            Layout.preferredWidth: 22
            Layout.preferredHeight: 22
            visible: search.query !== ""
            focusPolicy: Qt.NoFocus
            text: qsTr("Clear Search")
            symbol: "cross"
            onClicked: search.query = ""
        }
    }

    Rectangle {
        Layout.fillWidth: true
        implicitHeight: 1
        color: Theme.separator
    }

    ListView {
        id: list

        Layout.fillWidth: true
        Layout.fillHeight: true
        Layout.leftMargin: 6
        Layout.rightMargin: 6
        clip: true
        topMargin: 6
        bottomMargin: 6
        spacing: 2
        boundsBehavior: Flickable.StopAtBounds
        model: search.rows
        ScrollBar.vertical: ScrollBar {}

        delegate: ChoiceRow {
            required property string key
            required property choice value

            width: ListView.view.width
            title: value.title
            detail: value.detail
            symbol: value.symbol
            canUse: value.isEnabled
            isSelected: key === search.selected
            isHighlighted: key === search.highlighted
            onUsed: search.pick(key)
        }

        Label {
            anchors.centerIn: parent
            width: parent.width - 20
            horizontalAlignment: Text.AlignHCenter
            visible: list.count === 0
            text: view.choices.length === 0 ? view.emptyText : qsTr("No Matches")
            textFormat: Text.PlainText
            color: Theme.secondaryText
            wrapMode: Text.Wrap
        }
    }
}
