pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// The runner's lines, shown as agents, whether each one's harness is there, and whether it's logged
// in.
FormSection {
    id: section

    required property RunnerLink link

    heading: qsTr("Agents")

    Component {
        id: loginSheet

        LineLoginSheet {}
    }

    Label {
        visible: section.link.lines.length === 0
        text: qsTr("This runner has no agents.")
        color: Theme.secondaryText
    }

    Repeater {
        model: section.link.lines

        delegate: RowLayout {
            id: row

            required property lineRow modelData

            Layout.fillWidth: true
            spacing: 12

            ColumnLayout {
                Layout.fillWidth: true
                spacing: 2

                TwoLines {
                    first: row.modelData.name
                    second: row.modelData.summary
                    secondColor: row.modelData.needsAttention ? Theme.orange : Theme.secondaryText
                }

                Label {
                    Layout.fillWidth: true
                    visible: text !== ""
                    text: row.modelData.updateText
                    textFormat: Text.PlainText
                    color: Theme.secondaryText
                    wrapMode: Text.Wrap
                }

                FailureLabel {
                    text: row.modelData.updateFailure
                }
            }

            BusyIndicator {
                Layout.preferredWidth: 24
                Layout.preferredHeight: 24
                visible: row.modelData.isUpdatingHarness
            }

            Button {
                visible: row.modelData.canUpdateHarness && !row.modelData.isUpdatingHarness
                text: qsTr("Update")
                onClicked: section.link.updateHarness(row.modelData.lineId)
            }

            Button {
                visible: row.modelData.needsLogin
                text: qsTr("Log In…")
                onClicked: {
                    section.link.startLogin(row.modelData.lineId);
                    (loginSheet.createObject(Overlay.overlay, {
                        link: section.link
                    }) as LineLoginSheet).open();
                }
            }
        }
    }

    FailureLabel {
        text: section.link.loginFailure
    }
}
