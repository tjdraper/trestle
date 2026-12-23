pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// The folders a new session can run in: the runner's projects or, once Browse… is chosen, any folder on
// its computer, in the same place.
Item {
    id: view

    required property SessionDraft draft
    readonly property RunnerLink link: draft?.link ?? null
    property bool isBrowsing: false

    // A folder was chosen by browsing, and the keyboard was in what's gone now.
    signal browsed

    // Another runner has other folders, so the list starts over.
    onLinkChanged: {
        isBrowsing = false;
        projects.clearSearch();
    }

    ChoiceListView {
        id: projects

        anchors.fill: parent
        visible: !view.isBrowsing
        prompt: qsTr("Search Projects")
        choices: view.draft?.folderChoices ?? []
        selected: view.draft?.folder ?? ""
        emptyText: view.link === null ? qsTr("No Runner Chosen") : view.link.isConnected ? qsTr("No Projects Yet") : view.link.statusSummary
        onChosen: key => view.draft.folder = key

        Button {
            Layout.preferredHeight: 26
            text: qsTr("Browse…")
            enabled: view.link?.isConnected ?? false
            onClicked: view.isBrowsing = true

            ToolTip.text: qsTr("Choose any folder on %1").arg(view.link?.name ?? "")
            ToolTip.visible: hovered
            ToolTip.delay: 600
        }
    }

    Loader {
        anchors.fill: parent
        active: view.isBrowsing && view.link !== null

        sourceComponent: FolderBrowserView {
            link: view.link
            startingAt: view.draft.folder
            onChosen: folder => {
                view.draft.folder = folder;
                view.isBrowsing = false;
                view.browsed();
            }
            onCancelled: {
                view.isBrowsing = false;
                projects.focusSearch();
            }
        }
    }
}
