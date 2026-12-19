import QtQuick

import Trestle

Rectangle {
    required property RunnerLink link

    implicitWidth: 8
    implicitHeight: 8
    radius: 4
    color: {
        switch (link.status) {
        case RunnerLink.Connected:
            return Theme.green;
        case RunnerLink.Connecting:
            return Theme.yellow;
        case RunnerLink.Unreachable:
            return Theme.tertiaryText;
        default:
            return Theme.red;
        }
    }
    Accessible.role: Accessible.Indicator
    Accessible.name: link.statusSummary
}
