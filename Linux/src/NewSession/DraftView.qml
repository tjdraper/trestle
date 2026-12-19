pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// A new session in a tab of its own: the runner, the agent when the runner has more than one, the
// folder, and its first prompt, which starts it. The composer takes the prompt's place (G3).
FocusScope {
    id: view

    required property SessionDraft draft
    readonly property RunnerLink link: draft?.link ?? null
    property bool isBrowsing: false

    Rectangle {
        anchors.fill: parent
        color: Theme.content
    }

    ScrollView {
        id: scroll

        anchors.fill: parent
        focus: true
        contentWidth: availableWidth
        contentHeight: Math.max(view.height, form.implicitHeight + 48)

        Item {
            width: scroll.availableWidth
            height: scroll.contentHeight

            ColumnLayout {
                id: form

                anchors.centerIn: parent
                width: Math.min(parent.width - 48, 560)
                spacing: 14

                Label {
                    Layout.alignment: Qt.AlignHCenter
                    text: qsTr("New Session")
                    color: Theme.text
                    font.pointSize: Application.font.pointSize * 1.4
                    font.bold: true
                }

                GridLayout {
                    Layout.fillWidth: true
                    columns: 2
                    columnSpacing: 12
                    rowSpacing: 10

                    Label {
                        text: qsTr("Runner")
                        color: Theme.secondaryText
                    }

                    Button {
                        id: runnerButton

                        Layout.fillWidth: true
                        text: view.link?.name ?? qsTr("Choose a Runner")
                        onClicked: runnerMenu.popup(runnerButton, 0, runnerButton.height)

                        FittedMenu {
                            id: runnerMenu

                            Instantiator {
                                model: view.draft?.runners ?? []

                                delegate: CommandItem {
                                    required property RunnerLink modelData

                                    text: modelData.isConnected ? modelData.name : qsTr("%1 (%2)").arg(modelData.name).arg(modelData.statusSummary)
                                    enabled: modelData.isConnected
                                    onTriggered: {
                                        view.isBrowsing = false;
                                        view.draft.chooseRunner(modelData.linkId);
                                    }
                                }

                                onObjectAdded: (index, object) => runnerMenu.insertItem(index, object as CommandItem)
                                onObjectRemoved: (index, object) => runnerMenu.removeItem(object as CommandItem)
                            }
                        }
                    }

                    Label {
                        visible: agentButton.visible
                        text: qsTr("Agent")
                        color: Theme.secondaryText
                    }

                    Button {
                        id: agentButton

                        Layout.fillWidth: true
                        visible: (view.link?.lines.length ?? 0) > 1
                        text: view.link?.lines.find(line => line.lineId === view.draft.lineId)?.name ?? qsTr("Choose an Agent")
                        onClicked: agentMenu.popup(agentButton, 0, agentButton.height)

                        FittedMenu {
                            id: agentMenu

                            Instantiator {
                                model: view.link?.lines ?? []

                                delegate: CommandItem {
                                    required property lineRow modelData
                                    readonly property bool isUsable: modelData.isRunning && !modelData.needsLogin

                                    text: isUsable ? modelData.name : qsTr("%1 (%2)").arg(modelData.name).arg(modelData.summary)
                                    enabled: isUsable
                                    onTriggered: view.draft.lineId = modelData.lineId
                                }

                                onObjectAdded: (index, object) => agentMenu.insertItem(index, object as CommandItem)
                                onObjectRemoved: (index, object) => agentMenu.removeItem(object as CommandItem)
                            }
                        }
                    }

                    Label {
                        text: qsTr("Folder")
                        color: Theme.secondaryText
                    }

                    Button {
                        id: folderButton

                        Layout.fillWidth: true
                        text: view.draft?.folderName || qsTr("Choose a Folder")
                        ToolTip.text: view.draft?.folder ?? ""
                        ToolTip.visible: hovered && ToolTip.text !== ""
                        ToolTip.delay: 600
                        onClicked: folderMenu.popup(folderButton, 0, folderButton.height)

                        FittedMenu {
                            id: folderMenu

                            CommandItem {
                                text: qsTr("Other Folder…")
                                enabled: view.link?.isConnected ?? false
                                onTriggered: view.isBrowsing = true
                            }

                            MenuSeparator {}

                            Instantiator {
                                model: view.draft?.projects ?? []

                                delegate: CommandItem {
                                    required property var modelData

                                    text: modelData.name
                                    detail: modelData.path
                                    onTriggered: {
                                        view.isBrowsing = false;
                                        view.draft.folder = modelData.path;
                                    }
                                }

                                onObjectAdded: (index, object) => folderMenu.insertItem(index + 2, object as CommandItem)
                                onObjectRemoved: (index, object) => folderMenu.removeItem(object as CommandItem)
                            }
                        }
                    }
                }

                // With one agent there's nothing to choose, but a problem with it still shows.
                Label {
                    readonly property var problem: view.link?.lines.length === 1 && (view.link.lines[0].needsAttention || !view.link.lines[0].isRunning) ? view.link.lines[0] : null

                    Layout.fillWidth: true
                    visible: problem !== null
                    text: problem === null ? "" : qsTr("%1: %2").arg(problem.name).arg(problem.summary)
                    textFormat: Text.PlainText
                    color: Theme.secondaryText
                    wrapMode: Text.Wrap
                }

                Loader {
                    Layout.fillWidth: true
                    active: view.isBrowsing && view.link !== null
                    visible: active

                    sourceComponent: FolderBrowserView {
                        link: view.link
                        startingAt: view.draft.folder
                        onChosen: folder => {
                            view.draft.folder = folder;
                            view.isBrowsing = false;
                            prompt.forceActiveFocus();
                        }
                        onCancelled: {
                            view.isBrowsing = false;
                            prompt.forceActiveFocus();
                        }
                    }
                }

                ScrollView {
                    Layout.fillWidth: true
                    Layout.preferredHeight: 140
                    focus: true

                    TextArea {
                        id: prompt

                        focus: true
                        placeholderText: qsTr("What should it do?")
                        placeholderTextColor: Theme.tertiaryText
                        color: Theme.text
                        selectionColor: Theme.accent
                        selectedTextColor: Theme.accentText
                        wrapMode: TextEdit.Wrap
                        textFormat: TextEdit.PlainText
                        enabled: !(view.draft?.isStarting ?? false)
                        onTextChanged: view.draft.prompt = text
                        Keys.onReturnPressed: event => {
                            if (event.modifiers === Qt.ControlModifier) {
                                view.draft.start();
                            } else {
                                event.accepted = false;
                            }
                        }
                        // The draft outlasts this view, which is made again when its tab moves to another window.
                        Component.onCompleted: text = view.draft.prompt

                        background: Rectangle {
                            color: Theme.window
                            border.color: prompt.activeFocus ? Theme.accent : Theme.separator
                            radius: Math.min(6, Theme.radius)
                        }
                    }
                }

                FailureLabel {
                    text: view.draft?.failure ?? ""
                }

                RowLayout {
                    Layout.alignment: Qt.AlignRight
                    spacing: 8

                    BusyIndicator {
                        Layout.preferredWidth: 24
                        Layout.preferredHeight: 24
                        visible: view.draft?.isStarting ?? false
                    }

                    Button {
                        text: qsTr("Start")
                        highlighted: true
                        enabled: view.draft?.canStart ?? false
                        ToolTip.text: qsTr("Start (Ctrl+Return)")
                        ToolTip.visible: hovered
                        ToolTip.delay: 600
                        onClicked: view.draft.start()
                    }
                }
            }
        }
    }
}
