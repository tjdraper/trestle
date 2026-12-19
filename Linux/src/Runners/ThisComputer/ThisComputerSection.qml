import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// Setting up the runner on this computer.
FormSection {
    id: section

    required property LocalRunnerService service
    readonly property bool canTurnOn: service.state === LocalRunnerService.Off || service.state === LocalRunnerService.Stopped

    heading: qsTr("This Computer")

    RowLayout {
        Layout.fillWidth: true
        spacing: 12

        TwoLines {
            first: qsTr("Run the runner at login")
            second: section.service.summary
        }

        BusyIndicator {
            Layout.preferredWidth: 24
            Layout.preferredHeight: 24
            visible: section.service.isInstalling
        }

        Button {
            visible: section.canTurnOn
            enabled: !section.service.isInstalling
            text: qsTr("Turn On")
            onClicked: section.service.install()
        }
    }

    FailureLabel {
        text: section.service.failure
    }
}
