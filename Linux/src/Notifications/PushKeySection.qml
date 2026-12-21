pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// The runner's key for Apple's push service, which it notifies iPhones and iPads with, and whether it
// warns before their TestFlight builds expire.
FormSection {
    id: section

    required property RunnerLink link

    heading: qsTr("iPhone and iPad Notifications")
    footnote: section.link.notifications.isTooOld ? "" : qsTr("%1 notifies iPhones and iPads with a key from your Apple Developer account, a .p8 file made under Certificates, Identifiers & Profiles › Keys. Your team ID is under Membership details. %1 keeps its own copy and never sends it back.").arg(section.link.name)

    PushKeyForm {
        id: form

        link: section.link
    }

    Component {
        id: removeAlert

        Alert {
            message: qsTr("Remove %1’s push key?").arg(section.link.name)
            informative: qsTr("%1 stops notifying iPhones and iPads until it has a key again.").arg(section.link.name)
            confirm: qsTr("Remove")
            onConfirmed: form.remove()
            onClosed: destroy()
        }
    }

    Label {
        Layout.fillWidth: true
        visible: section.link.notifications.isTooOld
        text: qsTr("Update Trestle on %1 to set up its notifications.").arg(section.link.name)
        textFormat: Text.PlainText
        color: Theme.secondaryText
        wrapMode: Text.Wrap
    }

    RowLayout {
        Layout.fillWidth: true
        visible: !section.link.notifications.isTooOld
        spacing: 8

        TwoLines {
            first: qsTr("Apple push key")
            second: form.keyId === "" ? qsTr("None") : form.keyId
        }

        Button {
            visible: form.keyId !== "" && !form.isNaming
            text: qsTr("Remove…")
            onClicked: (removeAlert.createObject(Overlay.overlay) as Alert).open()
        }

        Button {
            visible: !form.isNaming
            text: form.keyId === "" ? qsTr("Choose…") : qsTr("Replace…")
            onClicked: form.choose(Window.window)
        }
    }

    GridLayout {
        Layout.fillWidth: true
        visible: form.isNaming
        columns: 2
        columnSpacing: 12
        rowSpacing: 8

        Label {
            text: qsTr("Key ID")
            color: Theme.text
        }

        TextField {
            id: keyIdField

            Layout.fillWidth: true
            text: form.namedKeyId
            placeholderText: qsTr("10 letters and digits")
            Accessible.name: qsTr("Key ID")
            onAccepted: useButton.clicked()
        }

        Label {
            text: qsTr("Team ID")
            color: Theme.text
        }

        TextField {
            id: teamIdField

            Layout.fillWidth: true
            placeholderText: qsTr("10 letters and digits")
            Accessible.name: qsTr("Team ID")
            onAccepted: useButton.clicked()
        }
    }

    RowLayout {
        Layout.fillWidth: true
        visible: form.isNaming
        spacing: 8

        Item {
            Layout.fillWidth: true
        }

        Button {
            text: qsTr("Cancel")
            onClicked: form.cancel()
        }

        Button {
            id: useButton

            text: qsTr("Use Key")
            highlighted: true
            enabled: keyIdField.text.trim() !== "" && teamIdField.text.trim() !== ""
            onClicked: {
                if (enabled) {
                    form.give(keyIdField.text, teamIdField.text);
                }
            }
        }
    }

    CheckBox {
        id: warnBox

        Layout.fillWidth: true
        visible: form.offersExpiryWarnings
        leftPadding: 0
        text: qsTr("Warn before TestFlight builds expire")
        checked: form.warnsBeforeExpiry
        onToggled: {
            form.warnBeforeExpiry(checked);
            checked = Qt.binding(() => form.warnsBeforeExpiry);
        }
    }

    Label {
        Layout.fillWidth: true
        visible: form.offersExpiryWarnings
        text: qsTr("With several runners, one sending these is enough.")
        color: Theme.secondaryText
        wrapMode: Text.Wrap
    }

    FailureLabel {
        text: form.failure
    }
}
