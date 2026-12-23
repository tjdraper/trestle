import QtQuick

import Trestle

// A new session in a tab of its own: the runner, the agent, and the folder in the middle of the empty
// transcript, and the composer below them, whose first send starts it.
FocusScope {
    id: view

    required property SessionTab tab
    required property AppSession session
    required property TabWindow window
    readonly property int pixels: session.sessionSettings.pixels(window.tabs.sessionWidth || session.sessionSettings.width)

    onActiveFocusChanged: {
        if (activeFocus && window.activeFocusItem === view) {
            composerView.focusEditor();
        }
    }

    Rectangle {
        anchors.fill: parent
        color: Theme.content
    }

    PlaceChooser {
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.bottom: composerView.top
        enabled: !view.tab.composer.isSending
        draft: view.tab.draft
        pixels: view.pixels
        onFolderBrowsed: composerView.focusEditor()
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
        pixels: view.pixels
    }

    FileDropOverlay {
        anchors.fill: parent
        composer: view.tab.composer
        editor: composerView.promptEditor
    }
}
