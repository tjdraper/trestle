pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// One runner: how it's reached, the forms its lines ask outside any session, its lines and their
// logins, the devices paired with it, its push key, and its settings.
ScrollView {
    id: view

    required property RunnerLink link
    required property LocalRunnerService localRunner

    signal forgetRequested(string linkId)

    contentWidth: availableWidth
    background: Rectangle {
        color: Theme.window
    }

    Component {
        id: forgetAlert

        Alert {
            property string linkId

            message: qsTr("Forget %1?").arg(view.link.name)
            informative: qsTr("This computer stops using %1, and revokes its own access there. Using it again means pairing again.").arg(view.link.name)
            confirm: qsTr("Forget")
            onConfirmed: view.forgetRequested(linkId)
            onClosed: destroy()
        }
    }

    Item {
        implicitWidth: view.availableWidth
        implicitHeight: page.implicitHeight + 40

        ColumnLayout {
            id: page

            anchors.top: parent.top
            anchors.topMargin: 20
            anchors.horizontalCenter: parent.horizontalCenter
            width: Math.min(parent.width - 40, 640)
            spacing: 20

            ColumnLayout {
                Layout.fillWidth: true
                spacing: 2

                Label {
                    Layout.fillWidth: true
                    text: view.link.name
                    textFormat: Text.PlainText
                    color: Theme.text
                    font.bold: true
                    font.pointSize: Application.font.pointSize * 1.5
                    elide: Text.ElideRight
                }

                Label {
                    Layout.fillWidth: true
                    visible: view.link.version !== ""
                    text: qsTr("Trestle %1").arg(view.link.version)
                    textFormat: Text.PlainText
                    color: Theme.secondaryText
                    elide: Text.ElideRight
                }
            }

            ThisComputerSection {
                visible: view.link.isLocal
                service: view.localRunner
            }

            FormSection {
                visible: !view.link.isConnected

                RowLayout {
                    Layout.fillWidth: true
                    spacing: 12

                    TwoLines {
                        first: view.link.statusDetail
                        second: view.link.status === RunnerLink.Unreachable ? qsTr("Trestle keeps trying, and connects once it’s back.") : ""
                    }

                    Button {
                        visible: view.link.status === RunnerLink.Unreachable
                        text: qsTr("Try Again")
                        onClicked: view.link.reconnect()
                    }
                }
            }

            LineFormsSection {
                link: view.link
            }

            LinesSection {
                visible: view.link.isConnected
                link: view.link
            }

            DevicesSection {
                visible: view.link.isConnected
                link: view.link
            }

            PushKeySection {
                visible: view.link.isConnected
                link: view.link
            }

            RunnerSettingsSection {
                visible: view.link.isConnected
                link: view.link
            }

            Button {
                visible: !view.link.isLocal
                text: qsTr("Forget This Runner…")
                onClicked: (forgetAlert.createObject(Overlay.overlay, {
                    linkId: view.link.linkId
                }) as Alert).open()
            }
        }
    }
}
