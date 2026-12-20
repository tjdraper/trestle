pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// The app's settings: every runner it uses, with the chosen one's lines, devices, and settings.
Window {
    id: window

    required property AppSession session
    readonly property RunnersStore runners: session.runners
    readonly property RunnerLink chosen: runners.chosen
    // The sessions' page shows in place of a runner's.
    property bool showsSessions: false

    width: 900
    height: 640
    minimumWidth: 640
    minimumHeight: 420
    title: qsTr("Settings")
    color: Theme.window
    // Anything may have been installed or started in a terminal while the person was away.
    onActiveChanged: {
        if (active) {
            session.localRunner.refresh();
        }
    }

    Shortcut {
        sequences: [StandardKey.Quit]
        onActivated: window.session.tabs.quit()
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

            ItemDelegate {
                Layout.fillWidth: true
                Layout.topMargin: 10
                text: qsTr("Sessions")
                highlighted: window.showsSessions
                onClicked: window.showsSessions = true
            }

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
                onActiveFocusChanged: {
                    if (activeFocus) {
                        window.showsSessions = false;
                    }
                }
                Keys.onUpPressed: window.runners.chosenIndex = list.currentIndex - 1
                Keys.onDownPressed: window.runners.chosenIndex = list.currentIndex + 1

                delegate: RunnerRow {
                    required property int index
                    required property RunnerLink modelData

                    width: list.width
                    link: modelData
                    isChosen: modelData === window.chosen && !window.showsSessions
                    hasFocus: isChosen && list.activeFocus
                    onClicked: {
                        list.forceActiveFocus();
                        window.showsSessions = false;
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
            }
        }

        Rectangle {
            Layout.preferredWidth: 1
            Layout.fillHeight: true
            color: Theme.separator
        }

        SessionSettingsView {
            Layout.fillWidth: true
            Layout.fillHeight: true
            visible: window.showsSessions
            settings: window.session.sessionSettings
        }

        RunnerDetailView {
            Layout.fillWidth: true
            Layout.fillHeight: true
            visible: !window.showsSessions
            link: window.chosen
            localRunner: window.session.localRunner
            onForgetRequested: linkId => window.runners.forget(linkId)
        }
    }
}
