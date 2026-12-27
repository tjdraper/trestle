pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// The native bar for what needs a person in a session (§10 of the plan).
Rectangle {
    id: view

    required property SessionBar bar
    required property int pixels
    // Return and Escape answer a request only while the prompt box is empty, so typing a prompt instead
    // can't answer it.
    required property bool takesKeys
    readonly property int shows: bar?.shows ?? SessionBar.Nothing

    implicitHeight: column.implicitHeight + 24
    visible: shows !== SessionBar.Nothing || (bar?.failure ?? "") !== ""
    color: Theme.window

    Rectangle {
        anchors.left: parent.left
        anchors.right: parent.right
        height: 1
        color: Theme.separator
    }

    SessionColumn {
        id: column

        anchors.left: parent.left
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        pixels: view.pixels
        spacing: 8

        RowLayout {
            Layout.fillWidth: true
            visible: (view.bar?.count ?? 0) > 1 && (permission.active || form.active)
            spacing: 4

            Label {
                text: qsTr("%1 of %2").arg((view.bar?.index ?? 0) + 1).arg(view.bar?.count ?? 0)
                color: Theme.secondaryText
            }

            SymbolButton {
                text: qsTr("Previous")
                symbol: "chevron"
                rotation: 180
                enabled: (view.bar?.index ?? 0) > 0
                onClicked: view.bar.index -= 1
            }

            SymbolButton {
                text: qsTr("Next")
                symbol: "chevron"
                enabled: (view.bar?.index ?? 0) < (view.bar?.count ?? 0) - 1
                onClicked: view.bar.index += 1
            }
        }

        Loader {
            id: permission

            Layout.fillWidth: true
            active: view.shows === SessionBar.Permission
            visible: active

            sourceComponent: PermissionRequestView {
                bar: view.bar
                isFront: view.takesKeys
            }
        }

        Loader {
            id: form

            Layout.fillWidth: true
            active: view.shows === SessionBar.Form || view.shows === SessionBar.UrlForm
            visible: active

            sourceComponent: FormRequestView {
                bar: view.bar
                isFront: view.takesKeys
            }
        }

        Loader {
            Layout.fillWidth: true
            active: view.shows === SessionBar.Login
            visible: active

            sourceComponent: LineLoginSteps {
                link: view.bar.link
            }
        }

        RowLayout {
            Layout.fillWidth: true
            visible: view.shows === SessionBar.Terminal || view.shows === SessionBar.LoginNeeded || view.shows === SessionBar.AnsweredElsewhere || view.shows === SessionBar.Imported
            spacing: 10

            SymbolIcon {
                name: view.shows === SessionBar.Terminal ? "terminal" : view.shows === SessionBar.LoginNeeded ? "person" : "check"
                tint: view.shows === SessionBar.LoginNeeded ? Theme.orange : Theme.secondaryText
            }

            Label {
                Layout.fillWidth: true
                text: {
                    switch (view.shows) {
                    case SessionBar.Terminal:
                        return qsTr("Open in a terminal on %1. Following without sending.").arg(view.bar.runnerName);
                    case SessionBar.LoginNeeded:
                        return qsTr("%1 on %2 needs you to log in.").arg(view.bar.lineName).arg(view.bar.runnerName);
                    case SessionBar.Imported:
                        return qsTr("Imported from %1, to read and search. It can’t go on here.").arg(view.bar.importedFrom);
                    case SessionBar.AnsweredElsewhere:
                        return view.bar.note;
                    default:
                        return "";
                    }
                }
                textFormat: Text.PlainText
                color: view.shows === SessionBar.AnsweredElsewhere || view.shows === SessionBar.Imported ? Theme.secondaryText : Theme.text
                wrapMode: Text.Wrap
            }

            Button {
                visible: view.shows === SessionBar.Terminal && view.bar.canTakeOver
                text: qsTr("Take Over")
                ToolTip.text: qsTr("Open the session here, once you’ve quit Claude in the terminal")
                ToolTip.visible: hovered
                ToolTip.delay: 600
                onClicked: view.bar.takeOver()
            }

            Button {
                visible: view.shows === SessionBar.LoginNeeded
                text: qsTr("Log In…")
                highlighted: true
                onClicked: view.bar.logIn()
            }
        }

        FailureLabel {
            text: view.bar?.failure ?? ""
        }
    }
}
