pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// The sessions where the sidebar points, through the filters: what needs you and what's pinned first,
// then by day. While searching, the matches from every runner, best first.
FocusScope {
    id: view

    required property AppSession session
    required property AppActions actions
    readonly property DashboardModel model: session.dashboard

    function takeFocus() {
        list.forceActiveFocus();
    }

    Rectangle {
        anchors.fill: parent
        color: Theme.content
    }

    ListView {
        id: list

        anchors.fill: parent
        focus: true
        activeFocusOnTab: true
        clip: true
        boundsBehavior: Flickable.StopAtBounds
        keyNavigationEnabled: false
        bottomMargin: 8
        model: view.model.sessions
        ScrollBar.vertical: ScrollBar {}
        Accessible.role: Accessible.List
        Accessible.name: qsTr("Sessions")

        section.property: "section"
        section.labelPositioning: ViewSection.InlineLabels | ViewSection.CurrentLabelAtStart
        section.delegate: Rectangle {
            id: heading

            required property string section

            width: list.width
            height: headingLabel.implicitHeight + 12
            z: 2
            color: Theme.content

            Label {
                id: headingLabel

                anchors.left: parent.left
                anchors.right: parent.right
                anchors.bottom: parent.bottom
                anchors.leftMargin: 18
                anchors.rightMargin: 18
                anchors.bottomMargin: 4
                text: heading.section
                textFormat: Text.PlainText
                color: Theme.secondaryText
                font.bold: true
                elide: Text.ElideRight
            }
        }

        Keys.onPressed: event => {
            const extending = event.modifiers === Qt.ShiftModifier;
            if (event.modifiers !== Qt.NoModifier && event.modifiers !== Qt.KeypadModifier && !extending) {
                if (event.matches(StandardKey.SelectAll)) {
                    view.model.selectAll();
                    event.accepted = true;
                }
                return;
            }
            switch (event.key) {
            case Qt.Key_Up:
                view.model.moveSelection(-1, extending);
                break;
            case Qt.Key_Down:
                view.model.moveSelection(1, extending);
                break;
            case Qt.Key_PageUp:
                view.model.moveSelection(-10, extending);
                break;
            case Qt.Key_PageDown:
                view.model.moveSelection(10, extending);
                break;
            case Qt.Key_Home:
                view.model.moveSelection(-list.count, extending);
                break;
            case Qt.Key_End:
                view.model.moveSelection(list.count, extending);
                break;
            case Qt.Key_Return:
            case Qt.Key_Enter:
                view.actions.open.trigger();
                break;
            default:
                return;
            }
            event.accepted = true;
        }

        Connections {
            target: view.model

            property int cursorRow: -1

            // The list is refreshed while a person scrolls, which shouldn't take them back.
            function onSelectionChanged() {
                const row = view.model.cursorRow;
                if (row >= 0 && row !== cursorRow) {
                    list.positionViewAtIndex(row, ListView.Contain);
                }
                cursorRow = row;
            }
        }

        delegate: SessionRowView {
            id: row

            width: list.width
            isSelected: view.model.selection.includes(key)
            hasFocus: list.activeFocus || view.model.query !== ""
            isRenaming: view.model.renamingKey === key
            onClicked: (extending, toggling) => {
                list.forceActiveFocus();
                view.model.click(key, extending, toggling);
            }
            onOpened: view.actions.open.trigger()
            onMenuRequested: {
                list.forceActiveFocus();
                view.model.selectForMenu(key);
                rowMenu.popup();
            }
            onRenamed: title => {
                view.session.commands.endRenaming(title);
                list.forceActiveFocus();
            }
            onRenamingCancelled: {
                view.session.commands.cancelRenaming();
                list.forceActiveFocus();
            }
        }
    }

    SessionMenu {
        id: rowMenu

        actions: view.actions
    }

    ColumnLayout {
        anchors.centerIn: parent
        width: Math.min(parent.width - 40, 360)
        visible: view.model.emptyTitle !== ""
        spacing: 10

        Label {
            Layout.fillWidth: true
            horizontalAlignment: Text.AlignHCenter
            text: view.model.emptyTitle
            textFormat: Text.PlainText
            color: Theme.secondaryText
            font.pointSize: Application.font.pointSize * 1.25
            wrapMode: Text.Wrap
        }

        Button {
            Layout.alignment: Qt.AlignHCenter
            visible: view.model.filters.isFiltering
            text: qsTr("Clear Filters")
            onClicked: view.model.filters.clear()
        }
    }
}
