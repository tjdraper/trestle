pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls

import Trestle

// The notices: a bell showing how many there are, opening them in a panel, and showing what each
// notice's buttons open in this window.
AbstractButton {
    id: button

    required property TabWindow window
    readonly property NoticesStore store: window.session.notices
    readonly property int count: store.notices.length
    // The runner a login started here runs on, whose failure to start shows in the panel.
    property RunnerLink loginLink: null

    function perform(action: noticeAction) {
        switch (store.perform(action)) {
        case NoticesStore.UpdateSheet:
            panel.close();
            window.present(updateSheet, {
                updater: window.session.updater
            });
            break;
        case NoticesStore.LoginSheet:
            panel.close();
            loginLink = store.link(action.runnerId);
            window.present(loginSheet, {
                link: loginLink
            });
            break;
        case NoticesStore.SandboxSheet:
            panel.close();
            window.present(sandboxSheet, {
                sandbox: window.session.transcriptSandbox
            });
            break;
        case NoticesStore.Settings:
            panel.close();
            window.session.showSettings(action.runnerId);
            break;
        default:
            break;
        }
    }

    implicitWidth: content.implicitWidth + 20
    focusPolicy: Qt.NoFocus
    Accessible.name: count === 0 ? qsTr("Notices") : qsTr("%n Notices", "", count)
    Accessible.role: Accessible.ButtonDropDown
    onClicked: panel.visible ? panel.close() : panel.open()

    ToolTip.text: count === 0 ? qsTr("Nothing needs attention") : qsTr("What needs attention across your runners")
    ToolTip.visible: hovered && !panel.visible
    ToolTip.delay: 800

    background: Rectangle {
        color: Theme.fill
        visible: button.hovered || panel.visible
    }

    contentItem: Item {
        Row {
            id: content

            anchors.centerIn: parent
            spacing: 3

            SymbolIcon {
                anchors.verticalCenter: parent.verticalCenter
                name: "bell"
                tint: button.count > 0 ? Theme.orange : Theme.secondaryText
            }

            Label {
                anchors.verticalCenter: parent.verticalCenter
                visible: button.count > 0
                text: button.count
                color: Theme.text
                font.features: {
                    "tnum": 1
                }
            }
        }
    }

    NoticesPanel {
        id: panel

        x: button.width - width
        y: button.height
        notices: button.store.notices
        failure: button.loginLink?.loginFailure ?? ""
        onPerformed: action => button.perform(action)
    }

    Component {
        id: updateSheet

        UpdateSheet {}
    }

    Component {
        id: sandboxSheet

        TranscriptSandboxSheet {}
    }

    Component {
        id: loginSheet

        LineLoginSheet {}
    }
}
