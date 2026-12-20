import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// "Working" with a spinner, just above the composer while a turn runs, where a person typing or reading
// the end of the transcript sees it. While the turn waits on a person, the bar above shows what it waits
// on instead. Between turns, it says when the agent will go on by itself.
SessionColumn {
    id: line

    required property SessionFollower follower
    // How long the turn has run, in seconds, or below 0 when the runner hasn't said.
    property int seconds: -1
    readonly property bool isWaiting: (follower?.activity ?? 0) === SessionFollower.WaitingOnBackground

    function tick() {
        seconds = follower?.turnSeconds() ?? -1;
    }

    visible: (follower?.activity ?? 0) !== SessionFollower.NoActivity
    onVisibleChanged: tick()

    Timer {
        interval: 1000
        repeat: true
        running: line.visible && line.follower.activity === SessionFollower.Turn
        triggeredOnStart: true
        onTriggered: line.tick()
    }

    RowLayout {
        Layout.fillWidth: true
        Layout.topMargin: 6
        Layout.bottomMargin: 6
        spacing: 8

        HoverHandler {
            id: hover
        }

        SymbolIcon {
            visible: line.isWaiting
            name: "hourglass"
        }

        BusyIndicator {
            Layout.preferredWidth: 20
            Layout.preferredHeight: 20
            visible: !line.isWaiting
            running: line.visible && visible
        }

        Label {
            Layout.fillWidth: true
            text: {
                if (line.follower?.activity !== SessionFollower.Turn) {
                    return line.follower?.activityText ?? "";
                }
                return line.seconds < 0 ? qsTr("Working…") : qsTr("Working… %1:%2").arg(Math.floor(line.seconds / 60)).arg(String(line.seconds % 60).padStart(2, "0"));
            }
            textFormat: Text.PlainText
            color: Theme.secondaryText
            elide: Text.ElideMiddle
            ToolTip.text: line.follower?.backgroundNames ?? ""
            ToolTip.visible: hover.hovered && line.isWaiting
            ToolTip.delay: 600
        }
    }
}
