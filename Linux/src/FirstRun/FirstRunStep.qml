import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// One step of the first run: its number, or a check once it's done, its title, and below them what
// it says and offers while it's the step to act on.
Rectangle {
    id: step

    enum Progress {
        Waiting,
        Current,
        Done,
        Skipped
    }

    required property int number
    required property string title
    required property int progress
    default property alias content: box.data

    readonly property string progressName: {
        switch (progress) {
        case FirstRunStep.Waiting:
            return qsTr("not yet");
        case FirstRunStep.Current:
            return qsTr("to do");
        case FirstRunStep.Done:
            return qsTr("done");
        default:
            return qsTr("skipped");
        }
    }

    Layout.fillWidth: true
    implicitHeight: row.implicitHeight + 32
    color: Theme.content
    border.color: Theme.separator
    radius: Math.min(6, Theme.radius)
    opacity: progress === FirstRunStep.Waiting ? 0.55 : 1
    enabled: progress !== FirstRunStep.Waiting
    Accessible.role: Accessible.Grouping
    Accessible.name: qsTr("%1, %2").arg(step.title).arg(step.progressName)

    RowLayout {
        id: row

        anchors.left: parent.left
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.margins: 16
        spacing: 12

        Label {
            Layout.alignment: Qt.AlignTop
            Layout.preferredWidth: 20
            horizontalAlignment: Text.AlignHCenter
            text: step.progress === FirstRunStep.Done ? "✓" : step.progress === FirstRunStep.Skipped ? "–" : step.number
            color: step.progress === FirstRunStep.Done ? Theme.green : step.progress === FirstRunStep.Current ? Theme.text : Theme.secondaryText
            font.bold: true
        }

        ColumnLayout {
            id: box

            Layout.fillWidth: true
            spacing: 8

            Label {
                Layout.fillWidth: true
                text: step.title
                color: Theme.text
                font.bold: true
                wrapMode: Text.Wrap
            }
        }
    }
}
