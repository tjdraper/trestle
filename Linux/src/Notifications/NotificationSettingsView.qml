pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// Which notifications this computer gets from each of its runners, which each runner keeps (§12 of the
// plan).
ScrollView {
    id: view

    required property RunnersStore runners
    required property PushHolding pushHolding

    contentWidth: availableWidth
    background: Rectangle {
        color: Theme.window
    }
    // Another device may have changed them since this one connected.
    onVisibleChanged: {
        if (visible) {
            for (const link of view.runners.links) {
                link.notifications.reload();
            }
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

            Label {
                text: qsTr("Notifications")
                color: Theme.text
                font.bold: true
                font.pointSize: Application.font.pointSize * 1.5
            }

            Repeater {
                model: view.runners.links

                delegate: FormSection {
                    id: section

                    required property RunnerLink modelData
                    readonly property RunnerNotifications notifications: modelData.notifications

                    heading: modelData.name

                    Label {
                        Layout.fillWidth: true
                        visible: !section.modelData.isConnected
                        text: qsTr("%1 isn’t connected.").arg(section.modelData.name)
                        textFormat: Text.PlainText
                        color: Theme.secondaryText
                        wrapMode: Text.Wrap
                    }

                    Label {
                        Layout.fillWidth: true
                        visible: section.modelData.isConnected && section.notifications.isTooOld
                        text: qsTr("Update Trestle on %1 to set up its notifications.").arg(section.modelData.name)
                        textFormat: Text.PlainText
                        color: Theme.secondaryText
                        wrapMode: Text.Wrap
                    }

                    CheckBox {
                        Layout.fillWidth: true
                        visible: section.modelData.isConnected && section.notifications.isLoaded
                        leftPadding: 0
                        text: qsTr("When a session needs you")
                        checked: section.notifications.needsYou
                        onToggled: {
                            section.notifications.choose(checked, section.notifications.finished);
                            checked = Qt.binding(() => section.notifications.needsYou);
                        }
                    }

                    CheckBox {
                        Layout.fillWidth: true
                        visible: section.modelData.isConnected && section.notifications.isLoaded
                        leftPadding: 0
                        text: qsTr("When a session finishes")
                        checked: section.notifications.finished
                        onToggled: {
                            section.notifications.choose(section.notifications.needsYou, checked);
                            checked = Qt.binding(() => section.notifications.finished);
                        }
                    }

                    FailureLabel {
                        text: section.notifications.failure
                    }
                }
            }

            Label {
                Layout.fillWidth: true
                Layout.topMargin: -12
                text: qsTr("These are for this computer alone, and show while Trestle is open. Each device has its own.")
                color: Theme.secondaryText
                wrapMode: Text.Wrap
            }

            FormSection {
                heading: qsTr("iPhone and iPad")
                footnote: qsTr("A session that finishes notifies them once you’ve stepped away, and one that needs you after 30 seconds. Turn this off on a computer that agents drive and nobody works at.")

                CheckBox {
                    Layout.fillWidth: true
                    leftPadding: 0
                    text: qsTr("Hold back their notifications while this computer is in use")
                    checked: view.pushHolding.isOn
                    onToggled: view.pushHolding.isOn = checked
                }
            }
        }
    }
}
