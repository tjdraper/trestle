pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// The devices paired with a runner, each of which can be revoked at once, and pairing another.
FormSection {
    id: section

    required property RunnerLink link

    heading: qsTr("Paired Devices")
    footnote: section.link.canOpenPairing ? "" : qsTr("To pair other devices with %1 from here, pair with it again. This computer paired before it kept a key for that.").arg(section.link.name)

    Component {
        id: pairSheet

        PairDeviceSheet {}
    }

    Component {
        id: revokeAlert

        Alert {
            required property string deviceId
            required property string deviceName

            message: qsTr("Revoke %1?").arg(deviceName)
            informative: qsTr("It’s disconnected at once, and can’t use %1 again until it pairs again.").arg(section.link.name)
            confirm: qsTr("Revoke")
            onConfirmed: section.link.revoke(deviceId)
            onClosed: destroy()
        }
    }

    Label {
        visible: section.link.devices.length === 0
        text: qsTr("No devices have paired with this runner.")
        color: Theme.secondaryText
    }

    Repeater {
        model: section.link.devices

        delegate: RowLayout {
            id: row

            required property deviceRow modelData

            Layout.fillWidth: true
            spacing: 12

            ColumnLayout {
                Layout.fillWidth: true
                spacing: 2

                TwoLines {
                    first: row.modelData.isCurrent ? qsTr("%1 (this device)").arg(row.modelData.name) : row.modelData.name
                    second: row.modelData.summary
                }

                Label {
                    Layout.fillWidth: true
                    visible: text !== ""
                    text: row.modelData.expiryText
                    textFormat: Text.PlainText
                    color: row.modelData.hasExpired ? Theme.red : row.modelData.expiresSoon ? Theme.orange : Theme.secondaryText
                    wrapMode: Text.Wrap
                }
            }

            Button {
                visible: !row.modelData.isCurrent
                text: qsTr("Revoke…")
                onClicked: (revokeAlert.createObject(Overlay.overlay, {
                    deviceId: row.modelData.deviceId,
                    deviceName: row.modelData.name
                }) as Alert).open()
            }
        }
    }

    FailureLabel {
        text: section.link.devicesFailure
    }

    Button {
        visible: section.link.canOpenPairing
        text: qsTr("Pair a Device…")
        onClicked: (pairSheet.createObject(Overlay.overlay, {
            link: section.link
        }) as PairDeviceSheet).open()
    }
}
