pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// A session in its tab: the transcript, then what needs a person, then the composer, one above the other.
FocusScope {
    id: view

    required property SessionTab tab
    required property AppSession session
    required property TabWindow window
    readonly property string conversationWidth: window.tabs.sessionWidth || session.sessionSettings.width
    readonly property int pixels: session.sessionSettings.pixels(conversationWidth)
    // The tab in front of a window in front, with no sheet over it.
    readonly property bool isFront: tab.isSeen && window.sheetCount === 0
    readonly property bool isImported: (tab.bar?.importedFrom ?? "") !== ""

    onActiveFocusChanged: {
        if (activeFocus && window.activeFocusItem === view) {
            composerView.focusEditor();
        }
    }

    Connections {
        target: view.tab.composer

        function onSending() {
            view.tab.transcript?.scroll("end");
        }
    }

    Connections {
        target: view.tab.bar

        // The button that answered a request goes with it, and the keyboard would be left nowhere.
        function onRequestChanged() {
            Qt.callLater(() => {
                const focused = view.window.activeFocusItem;
                if (view.visible && (focused === null || focused === view || focused === view.window.contentItem)) {
                    composerView.focusEditor();
                }
            });
        }
    }

    Rectangle {
        anchors.fill: parent
        color: Theme.content
    }

    ColumnLayout {
        anchors.fill: parent
        spacing: 0

        Label {
            Layout.fillWidth: true
            padding: 10
            visible: text !== ""
            text: view.tab.follower?.note ?? ""
            textFormat: Text.PlainText
            color: Theme.secondaryText
            horizontalAlignment: Text.AlignHCenter
            wrapMode: Text.Wrap

            background: Rectangle {
                color: Theme.window
            }
        }

        TranscriptView {
            Layout.fillWidth: true
            Layout.fillHeight: true
            tab: view.tab
            settings: view.session.sessionSettings
            conversationWidth: view.conversationWidth
        }

        FileDownloadsBar {
            Layout.fillWidth: true
            downloads: view.session.downloads
            sessionId: view.tab.follower?.sessionId ?? ""
            pixels: view.pixels
        }

        SessionBarView {
            Layout.fillWidth: true
            bar: view.tab.bar
            pixels: view.pixels
            takesKeys: view.isFront && view.tab.composer.isEmpty
        }

        WorkingLine {
            Layout.fillWidth: true
            follower: view.tab.follower
            pixels: view.pixels
        }

        ComposerView {
            id: composerView

            Layout.fillWidth: true
            visible: !view.isImported
            composer: view.tab.composer
            settings: view.session.sessionSettings
            window: view.window
            isFront: view.isFront
            pixels: view.pixels
        }
    }

    FileDropOverlay {
        anchors.fill: parent
        enabled: !view.isImported
        composer: view.tab.composer
        editor: composerView.promptEditor
    }
}
