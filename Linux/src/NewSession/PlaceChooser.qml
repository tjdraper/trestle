import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// Where a new session runs: its runner, agent, and folder, each a list that's always there, in line with
// the composer below. Side by side where there's room, and otherwise the folders under the other two.
ScrollView {
    id: view

    required property SessionDraft draft
    // The conversation's width, or 0 for the whole window.
    required property int pixels
    readonly property RunnerLink link: draft?.link ?? null
    // Past this, a row's text and its checkmark are too far apart to read as one.
    readonly property int widest: 1100
    readonly property int gap: 12
    readonly property real room: column.width - column.margins
    readonly property real listsWidth: Math.min(room, column.pixels)
    readonly property bool isWide: listsWidth >= 580
    readonly property real sideWidth: isWide ? Math.min(listsWidth * 0.27, 240) : (listsWidth - gap) / 2
    readonly property real sideHeight: isWide ? folderHeight : height >= 400 ? 140 : 100
    readonly property real folderHeight: Math.max(180, Math.min(280, height - (isWide ? 110 : 290)))

    signal folderBrowsed

    contentWidth: availableWidth
    contentHeight: Math.max(height, column.implicitHeight + 32)

    SessionColumn {
        id: column

        y: Math.max(16, (view.contentHeight - implicitHeight) / 2)
        width: view.availableWidth
        height: implicitHeight
        pixels: view.pixels > 0 ? Math.min(view.pixels, view.widest) : view.widest
        spacing: 16

        // The tab's title says so too, so a short window does without.
        Label {
            Layout.alignment: Qt.AlignHCenter
            visible: view.height >= 400
            text: qsTr("New Session")
            color: Theme.text
            font.pointSize: Application.font.pointSize * 1.4
            font.bold: true
        }

        GridLayout {
            Layout.fillWidth: true
            columns: view.isWide ? 3 : 2
            columnSpacing: view.gap
            rowSpacing: view.gap

            ChoiceSection {
                Layout.preferredWidth: view.sideWidth
                Layout.maximumWidth: view.sideWidth
                title: qsTr("Runner")
                listHeight: view.sideHeight

                ChoiceListView {
                    anchors.fill: parent
                    prompt: qsTr("Search Runners")
                    choices: view.draft?.runnerChoices ?? []
                    selected: view.link?.linkId ?? ""
                    emptyText: qsTr("No Runners")
                    onChosen: key => view.draft.chooseRunner(key)
                }
            }

            ChoiceSection {
                Layout.preferredWidth: view.sideWidth
                Layout.maximumWidth: view.sideWidth
                title: qsTr("Agent")
                listHeight: view.sideHeight

                ChoiceListView {
                    anchors.fill: parent
                    prompt: qsTr("Search Agents")
                    choices: view.draft?.agentChoices ?? []
                    selected: view.draft?.lineId ?? ""
                    emptyText: view.link === null ? qsTr("No Runner Chosen") : view.link.isConnected ? qsTr("No Agents") : view.link.statusSummary
                    onChosen: key => view.draft.lineId = key
                }
            }

            ChoiceSection {
                Layout.fillWidth: true
                Layout.columnSpan: view.isWide ? 1 : 2
                title: qsTr("Folder")
                listHeight: view.folderHeight

                FolderChoices {
                    anchors.fill: parent
                    draft: view.draft
                    onBrowsed: view.folderBrowsed()
                }
            }
        }
    }
}
