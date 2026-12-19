pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// Every runner the app uses, with the chosen one's lines, devices, and settings.
Window {
    id: window

    required property AppSession session
    readonly property RunnersStore runners: session.runners
    readonly property RunnerLink chosen: runners.chosen

    width: 900
    height: 640
    minimumWidth: 640
    minimumHeight: 420
    title: qsTr("Trestle")
    color: Theme.window
    // Anything may have been installed or started in a terminal while the person was away.
    onActiveChanged: {
        if (active) {
            session.localRunner.refresh();
        }
    }

    Shortcut {
        sequences: [StandardKey.Quit]
        onActivated: Qt.quit()
    }

    Shortcut {
        sequences: [StandardKey.Close]
        onActivated: window.close()
    }

    Component {
        id: addRunnerSheet

        AddRunnerSheet {
            runners: window.runners
            onPaired: link => window.runners.choose(link.linkId)
        }
    }

    RowLayout {
        anchors.fill: parent
        spacing: 0

        ColumnLayout {
            Layout.preferredWidth: 220
            Layout.maximumWidth: 220
            Layout.fillHeight: true
            spacing: 0

            Label {
                Layout.margins: 14
                Layout.bottomMargin: 8
                text: qsTr("Runners")
                color: Theme.secondaryText
                font.bold: true
            }

            ListView {
                id: list

                Layout.fillWidth: true
                Layout.fillHeight: true
                clip: true
                model: window.runners.links
                activeFocusOnTab: true
                currentIndex: window.runners.chosenIndex
                keyNavigationEnabled: false
                Accessible.role: Accessible.List
                Accessible.name: qsTr("Runners")
                Keys.onUpPressed: window.runners.chosenIndex = list.currentIndex - 1
                Keys.onDownPressed: window.runners.chosenIndex = list.currentIndex + 1

                delegate: RunnerRow {
                    required property int index
                    required property RunnerLink modelData

                    width: list.width
                    link: modelData
                    isChosen: modelData === window.chosen
                    hasFocus: isChosen && list.activeFocus
                    onClicked: {
                        list.forceActiveFocus();
                        window.runners.chosenIndex = index;
                    }
                }
            }

            ColumnLayout {
                Layout.fillWidth: true
                Layout.margins: 12
                spacing: 8

                Label {
                    Layout.fillWidth: true
                    visible: window.runners.loadFailure !== ""
                    text: window.runners.loadFailure
                    color: Theme.secondaryText
                    wrapMode: Text.Wrap
                }

                Button {
                    Layout.fillWidth: true
                    visible: window.runners.loadFailure !== ""
                    text: qsTr("Try Again")
                    onClicked: window.runners.loadAgain()
                }

                Button {
                    Layout.fillWidth: true
                    text: qsTr("Add a Runner…")
                    onClicked: (addRunnerSheet.createObject(window.contentItem) as AddRunnerSheet).open()
                }

                Button {
                    Layout.fillWidth: true
                    text: qsTr("Welcome to Trestle…")
                    flat: true
                    onClicked: window.session.firstRun.request()
                }
            }
        }

        Rectangle {
            Layout.preferredWidth: 1
            Layout.fillHeight: true
            color: Theme.separator
        }

        RunnerDetailView {
            Layout.fillWidth: true
            Layout.fillHeight: true
            link: window.chosen
            localRunner: window.session.localRunner
            onForgetRequested: linkId => window.runners.forget(linkId)
        }
    }
}
