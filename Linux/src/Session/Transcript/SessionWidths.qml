pragma Singleton

import QtQuick

// The widths a conversation can run at, narrowest first, and their names.
QtObject {
    readonly property var choices: ["narrow", "medium", "wide", "full"]
    readonly property var titles: ({
            narrow: qsTr("Narrow"),
            medium: qsTr("Medium"),
            wide: qsTr("Wide"),
            full: qsTr("Full Width")
        })
}
