pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// A runner's network, sessions, and attachments settings (spec §6 and §11).
ColumnLayout {
    id: section

    required property RunnerLink link

    function showSettings() {
        addressesField.text = form.listenAddresses;
        portField.text = form.listenPort;
        closeAfterBox.value = form.closeAfterMinutes;
        allowRunnersBox.checked = form.allowsRunners;
    }

    Layout.fillWidth: true
    spacing: 20
    Component.onCompleted: section.showSettings()

    RunnerSettingsForm {
        id: form

        link: section.link
        onReset: section.showSettings()
    }

    Component {
        id: allowRunnersAlert

        Alert {
            message: qsTr("Let other runners drive %1?").arg(section.link.name)
            informative: qsTr("A runner you pair this way can start and prompt sessions here for any program running as you on its computer, such as an agent’s session there. It can’t answer permission requests.")
            confirm: qsTr("Allow")
            onConfirmed: form.allowRunners(true)
            onClosed: destroy()
        }
    }

    FormSection {
        heading: qsTr("Network")
        footnote: qsTr("IP addresses to serve paired devices on, separated by commas, such as this computer’s Tailscale address, or all.")

        GridLayout {
            Layout.fillWidth: true
            columns: 2
            columnSpacing: 12
            rowSpacing: 8

            Label {
                text: qsTr("Listen addresses")
                color: Theme.text
            }

            TextField {
                id: addressesField

                Layout.fillWidth: true
                placeholderText: qsTr("None: only this computer")
                Accessible.name: qsTr("Listen addresses")
                onAccepted: applyButton.clicked()
            }

            Label {
                text: qsTr("Port")
                color: Theme.text
            }

            TextField {
                id: portField

                Layout.preferredWidth: 90
                validator: IntValidator {
                    bottom: 1024
                    top: 65535
                }
                Accessible.name: qsTr("Port")
                onAccepted: applyButton.clicked()
            }
        }

        Button {
            id: applyButton

            Layout.alignment: Qt.AlignRight
            enabled: portField.acceptableInput && form.hasSettings && form.changesNetwork(addressesField.text, Number(portField.text))
            text: qsTr("Apply")
            onClicked: form.saveNetwork(addressesField.text, Number(portField.text))
        }
    }

    FormSection {
        heading: qsTr("Sessions")

        CheckBox {
            id: allowRunnersBox

            Layout.fillWidth: true
            leftPadding: 0
            text: qsTr("Let other runners drive this runner’s sessions")
            onToggled: {
                if (checked) {
                    // Off until the person confirms it and the runner has changed it.
                    checked = false;
                    (allowRunnersAlert.createObject(Overlay.overlay) as Alert).open();
                } else {
                    form.allowRunners(false);
                }
            }
        }

        RowLayout {
            Layout.fillWidth: true
            spacing: 12

            Label {
                Layout.fillWidth: true
                text: qsTr("Close idle sessions after")
                color: Theme.text
            }

            SpinBox {
                id: closeAfterBox

                from: 1
                to: 1440
                editable: true
                textFromValue: value => qsTr("%1 min").arg(value)
                valueFromText: text => parseInt(text)
                Accessible.name: qsTr("Close idle sessions after, in minutes")
                onValueModified: form.closeIdleSessionsAfter(value)
            }
        }
    }

    FormSection {
        heading: qsTr("Attachments")

        RowLayout {
            Layout.fillWidth: true
            spacing: 12

            Label {
                Layout.fillWidth: true
                text: qsTr("Saved files")
                color: Theme.text
            }

            Label {
                text: form.attachmentsSummary === "" ? "…" : form.attachmentsSummary
                color: Theme.secondaryText
            }
        }

        RowLayout {
            Layout.fillWidth: true
            spacing: 12

            Label {
                Layout.fillWidth: true
                text: qsTr("Clear files saved before")
                color: Theme.text
            }

            DateField {
                id: clearBefore
            }

            Button {
                text: qsTr("Clear")
                onClicked: form.clearAttachments(clearBefore.date)
            }
        }
    }

    FailureLabel {
        text: form.failure
    }
}
