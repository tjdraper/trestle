pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// How sessions show on this computer: the conversation's default width, its text size, and the hosts and
// runners whose images load without asking, each with a button to stop trusting it.
ScrollView {
    id: view

    required property SessionSettings settings

    contentWidth: availableWidth
    background: Rectangle {
        color: Theme.window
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

            Label {
                text: qsTr("Sessions")
                color: Theme.text
                font.bold: true
                font.pointSize: Application.font.pointSize * 1.5
            }

            FormSection {
                footnote: qsTr("Each window can choose its own width above its sessions, and go back to this one with View › Use Default Width. View › Bigger and Smaller change the text size in every window.")

                RowLayout {
                    Layout.fillWidth: true

                    Label {
                        Layout.fillWidth: true
                        text: qsTr("Conversation width: %1").arg(SessionWidths.titles[view.settings.width])
                        color: Theme.text
                        wrapMode: Text.Wrap
                    }

                    WidthPills {
                        current: view.settings.width
                        onChosen: width => view.settings.width = width
                    }
                }

                RowLayout {
                    Layout.fillWidth: true

                    Label {
                        Layout.fillWidth: true
                        text: qsTr("Text size")
                        color: Theme.text
                    }

                    TextSizeControl {
                        settings: view.settings
                    }
                }

                CheckBox {
                    text: qsTr("Wrap lines in code blocks")
                    checked: view.settings.wrapsCode
                    onToggled: view.settings.wrapsCode = checked
                }
            }

            FormSection {
                heading: qsTr("Prompts")
                footnote: qsTr("As you type, straight quotes turn curly and -- turns into a dash, except in code. Undo gives back what you typed.")

                CheckBox {
                    text: qsTr("Use smart quotes and dashes")
                    checked: view.settings.usesSmartPunctuation
                    onToggled: view.settings.usesSmartPunctuation = checked
                }
            }

            FormSection {
                heading: qsTr("Trusted Image Hosts")
                footnote: qsTr("Images in replies from these hosts load without asking. Images from other hosts wait until you choose to load them.")

                Label {
                    Layout.fillWidth: true
                    visible: view.settings.trustedHosts.length === 0
                    text: qsTr("None yet. Choose “Always load images from” on an image in a session to add its host.")
                    color: Theme.secondaryText
                    wrapMode: Text.Wrap
                }

                Repeater {
                    model: view.settings.trustedHosts

                    delegate: RowLayout {
                        id: host

                        required property string modelData

                        Layout.fillWidth: true

                        TwoLines {
                            first: host.modelData
                        }

                        Button {
                            text: qsTr("Remove")
                            onClicked: view.settings.forgetHost(host.modelData)
                        }
                    }
                }
            }

            FormSection {
                heading: qsTr("Trusted Runners")
                footnote: qsTr("Image files that sessions on these runners save load without asking. Images on other runners wait until you choose to load them.")

                Label {
                    Layout.fillWidth: true
                    visible: view.settings.trustedRunners.length === 0
                    text: qsTr("None yet. Choose “Always load images from” on an image a session saved to add its runner.")
                    color: Theme.secondaryText
                    wrapMode: Text.Wrap
                }

                Repeater {
                    model: view.settings.trustedRunners

                    delegate: RowLayout {
                        id: runner

                        required property var modelData

                        Layout.fillWidth: true

                        TwoLines {
                            first: runner.modelData.name
                        }

                        Button {
                            text: qsTr("Remove")
                            onClicked: view.settings.forgetRunner(runner.modelData.id)
                        }
                    }
                }
            }
        }
    }
}
