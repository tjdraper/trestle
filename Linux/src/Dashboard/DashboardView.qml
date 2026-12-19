pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// Every runner's sessions in one tab: the sidebar's places, the list, search across every runner, and
// starting a session (§11 of the plan).
FocusScope {
    id: view

    required property AppSession session
    required property TabWindow window
    required property AppActions actions
    readonly property DashboardModel model: session.dashboard

    Connections {
        target: view.model

        function onSearchFocusRequested() {
            searchField.forceActiveFocus();
            searchField.selectAll();
        }
    }

    Connections {
        target: view.session.commands

        function onDeletionAsked(question: string) {
            view.window.present(deletionSheet, {
                message: question
            });
        }

        function onFailed(reason: string) {
            view.window.present(failureSheet, {
                message: qsTr("Something Went Wrong"),
                informative: reason
            });
        }
    }

    Component {
        id: deletionSheet

        Alert {
            informative: qsTr("This deletes it in its harness too, and can’t be undone.")
            confirm: qsTr("Delete")
            onConfirmed: view.session.commands.confirmDeletion()
        }
    }

    Component {
        id: failureSheet

        Alert {
            confirm: qsTr("OK")
            canCancel: false
        }
    }

    Component {
        id: daysSheet

        ChooseDaysSheet {
            filters: view.model.filters
        }
    }

    ColumnLayout {
        anchors.fill: parent
        spacing: 0

        Rectangle {
            Layout.fillWidth: true
            implicitHeight: 46
            color: Theme.window

            RowLayout {
                anchors.fill: parent
                anchors.leftMargin: 10
                anchors.rightMargin: 10
                spacing: 6

                SymbolButton {
                    symbol: "sidebar"
                    text: view.actions.toggleSidebar.text
                    shortcutText: String(view.actions.toggleSidebar.shortcut)
                    onClicked: view.actions.toggleSidebar.trigger()
                }

                Item {
                    Layout.fillWidth: true
                }

                TextField {
                    id: searchField

                    Layout.fillWidth: true
                    Layout.preferredWidth: 520
                    Layout.maximumWidth: 520
                    leftPadding: 30
                    placeholderText: qsTr("Search All Runners")
                    placeholderTextColor: Theme.tertiaryText
                    color: Theme.text
                    Accessible.name: placeholderText
                    text: view.model.query
                    onTextEdited: view.model.query = text

                    background: Rectangle {
                        color: Theme.content
                        border.color: searchField.activeFocus ? Theme.accent : Theme.separator
                        radius: Math.min(6, Theme.radius)
                    }

                    SymbolIcon {
                        x: 9
                        anchors.verticalCenter: parent.verticalCenter
                        width: 14
                        height: 14
                        name: "search"
                    }

                    // The field keeps the keyboard while the arrows move through what it found.
                    Keys.onPressed: event => {
                        if (searchField.inputMethodComposing || (event.modifiers & ~Qt.KeypadModifier) !== Qt.NoModifier) {
                            return;
                        }
                        switch (event.key) {
                        case Qt.Key_Up:
                            view.model.moveSelection(-1, false);
                            break;
                        case Qt.Key_Down:
                            view.model.moveSelection(1, false);
                            break;
                        case Qt.Key_Return:
                        case Qt.Key_Enter:
                            view.session.commands.open();
                            break;
                        case Qt.Key_Escape:
                            view.model.query = "";
                            list.takeFocus();
                            break;
                        default:
                            return;
                        }
                        event.accepted = true;
                    }
                }

                Item {
                    Layout.fillWidth: true
                }

                FilterButton {
                    model: view.model
                    onDaysRequested: view.window.present(daysSheet, {})
                }

                SymbolButton {
                    symbol: "compose"
                    text: qsTr("New Session")
                    shortcutText: "Ctrl+N"
                    onClicked: view.actions.newSession.trigger()
                }
            }

            Rectangle {
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.bottom: parent.bottom
                height: 1
                color: Theme.separator
            }
        }

        RowLayout {
            Layout.fillWidth: true
            Layout.fillHeight: true
            spacing: 0

            DashboardSidebarView {
                Layout.preferredWidth: view.model.sidebarWidth
                Layout.maximumWidth: view.model.sidebarWidth
                Layout.fillHeight: true
                visible: view.model.isSidebarShown
                session: view.session
            }

            Rectangle {
                Layout.preferredWidth: 1
                Layout.fillHeight: true
                visible: view.model.isSidebarShown
                color: Theme.separator
                z: 1

                // Wider than the divider, so it's easy to grab.
                MouseArea {
                    property real startX: 0
                    property int startWidth: 0

                    anchors.centerIn: parent
                    width: 8
                    height: parent.height
                    cursorShape: Qt.SplitHCursor
                    preventStealing: true
                    onPressed: mouse => {
                        startX = mapToItem(view, mouse.x, 0).x;
                        startWidth = view.model.sidebarWidth;
                    }
                    onPositionChanged: mouse => view.model.sidebarWidth = startWidth + mapToItem(view, mouse.x, 0).x - startX
                }
            }

            SessionListView {
                id: list

                Layout.fillWidth: true
                Layout.fillHeight: true
                focus: true
                session: view.session
                actions: view.actions
            }
        }
    }
}
