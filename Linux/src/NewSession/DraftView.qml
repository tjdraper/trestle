pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// A new session in a tab of its own: the runner, the agent when the runner has more than one, and the
// folder in the middle of the empty transcript, and the composer below them, whose first send starts it.
FocusScope {
    id: view

    required property SessionTab tab
    required property AppSession session
    required property TabWindow window
    readonly property SessionDraft draft: tab.draft
    readonly property RunnerLink link: draft?.link ?? null
    property bool isBrowsing: false

    onActiveFocusChanged: {
        if (activeFocus && window.activeFocusItem === view) {
            composerView.focusEditor();
        }
    }

    Rectangle {
        anchors.fill: parent
        color: Theme.content
    }

    ScrollView {
        id: scroll

        anchors.left: parent.left
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.bottom: composerView.top
        enabled: !view.tab.composer.isSending
        contentWidth: availableWidth
        contentHeight: Math.max(view.height - composerView.height, form.implicitHeight + 48)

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
                        onClicked: runnerMenu.toggle()

                        ButtonMenu {
                            id: runnerMenu

                            y: runnerButton.height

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
                        onClicked: agentMenu.toggle()

                        ButtonMenu {
                            id: agentMenu

                            y: agentButton.height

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
                        onClicked: folderMenu.toggle()

                        ButtonMenu {
                            id: folderMenu

                            y: folderButton.height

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
                            composerView.focusEditor();
                        }
                        onCancelled: {
                            view.isBrowsing = false;
                            composerView.focusEditor();
                        }
                    }
                }
            }
        }
    }

    ComposerView {
        id: composerView

        anchors.left: parent.left
        anchors.right: parent.right
        anchors.bottom: parent.bottom
        composer: view.tab.composer
        settings: view.session.sessionSettings
        window: view.window
        isFront: view.tab.isSeen && view.window.sheetCount === 0
        pixels: view.session.sessionSettings.pixels(view.window.tabs.sessionWidth || view.session.sessionSettings.width)
    }

    FileDropOverlay {
        anchors.fill: parent
        composer: view.tab.composer
        editor: composerView.promptEditor
    }
}
