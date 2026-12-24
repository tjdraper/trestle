pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts
import QtWebChannel
import QtWebEngine

import Trestle

// Shows an image much larger than a session's window, from its bytes, drawn by a sandboxed page under
// the transcript's rules (§10 of the plan). It opens at a fixed size, which a tiling window manager
// floats above tiled windows, then lets a person resize it.
Window {
    id: window

    required property AppSession session
    readonly property QuickLook quickLook: session.quickLook
    property bool hasStarted: false
    property bool isReady: false
    // An image was asked for while the window was closed. It opens once the page knows its size.
    property bool isOpening: false
    property bool isFixed: true
    property int fixedWidth: 640
    property int fixedHeight: 480
    readonly property int smallestWidth: 360
    readonly property int smallestHeight: 240

    function present() {
        if (!hasStarted) {
            hasStarted = true;
            page.url = source.quickLookUrl;
        }
        if (visible) {
            page.runJavaScript(quickLook.showScript());
            quickLook.bringForward(window);
            return;
        }
        isOpening = true;
        if (isReady) {
            page.runJavaScript(quickLook.showScript());
        }
    }

    // As large as the image needs at its real size, up to most of the screen.
    function open(imageWidth: real, imageHeight: real) {
        isOpening = false;
        const width = imageWidth / Screen.devicePixelRatio;
        const height = imageHeight / Screen.devicePixelRatio;
        const roomWidth = Screen.desktopAvailableWidth * 0.9;
        const roomHeight = Screen.desktopAvailableHeight * 0.85 - bar.height;
        const scale = width > 0 && height > 0 ? Math.min(1, roomWidth / width, roomHeight / height) : 0;
        fixedWidth = Math.max(smallestWidth, Math.round(width * scale));
        fixedHeight = Math.max(smallestHeight, Math.round(height * scale) + bar.height);
        isFixed = true;
        window.width = fixedWidth;
        window.height = fixedHeight;
        quickLook.bringForward(window);
    }

    function sendAppearance() {
        if (isReady) {
            page.runJavaScript(quickLook.appearanceScript(Theme.dark, Theme.roles));
        }
    }

    width: fixedWidth
    height: fixedHeight
    minimumWidth: isFixed ? fixedWidth : smallestWidth
    maximumWidth: isFixed ? fixedWidth : 16777215
    minimumHeight: isFixed ? fixedHeight : smallestHeight
    maximumHeight: isFixed ? fixedHeight : 16777215
    title: quickLook.name
    color: Theme.window
    flags: Qt.Dialog

    palette.window: Theme.window
    palette.active.windowText: Theme.text
    palette.inactive.windowText: Theme.text
    palette.disabled.windowText: Theme.tertiaryText
    palette.base: Theme.content
    palette.active.text: Theme.text
    palette.inactive.text: Theme.text
    palette.disabled.text: Theme.tertiaryText
    palette.button: Theme.fill
    palette.active.buttonText: Theme.text
    palette.inactive.buttonText: Theme.text
    palette.disabled.buttonText: Theme.tertiaryText
    palette.highlight: Theme.accent
    palette.highlightedText: Theme.accentText
    palette.toolTipBase: Theme.content
    palette.toolTipText: Theme.text

    onVisibleChanged: {
        if (visible) {
            lifting.restart();
        } else {
            isOpening = false;
            page.runJavaScript(`quickLook.receive({type: "clear"})`);
            quickLook.clear();
        }
    }

    // Long enough for the window manager to have floated it at its fixed size.
    Timer {
        id: lifting

        interval: 500
        onTriggered: window.isFixed = false
    }

    Connections {
        target: window.quickLook

        function onRequested() {
            window.present();
        }
    }

    Connections {
        target: Theme

        function onChanged() {
            window.sendAppearance();
        }
    }

    Shortcut {
        sequences: ["Space", "Escape", StandardKey.Close]
        onActivated: window.close()
    }

    Shortcut {
        sequences: [StandardKey.Copy]
        onActivated: window.quickLook.copy()
    }

    TranscriptSource {
        id: source
    }

    // Off the record, since it has no storage name, so nothing of the image is written to the disk.
    WebEngineProfilePrototype {
        id: prototype
    }

    TranscriptPort {
        id: port

        onPosted: posted => {
            const message = JSON.parse(posted);
            switch (message.type) {
            case "ready":
                window.isReady = true;
                window.sendAppearance();
                if (window.isOpening) {
                    page.runJavaScript(window.quickLook.showScript());
                }
                break;
            case "shown":
                if (window.isOpening) {
                    window.open(message.width, message.height);
                }
                break;
            case "failed":
                if (window.isOpening) {
                    window.open(0, 0);
                }
                break;
            case "close":
                window.close();
                break;
            }
        }
    }

    ColumnLayout {
        anchors.fill: parent
        spacing: 0

        Pane {
            id: bar

            Layout.fillWidth: true
            padding: 6
            leftPadding: 12
            background: Rectangle {
                color: Theme.window
            }

            RowLayout {
                anchors.left: parent.left
                anchors.right: parent.right
                spacing: 6

                ColumnLayout {
                    Layout.fillWidth: true
                    spacing: 0

                    Label {
                        Layout.fillWidth: true
                        text: window.quickLook.name
                        textFormat: Text.PlainText
                        elide: Text.ElideMiddle
                        font.bold: true
                    }

                    Label {
                        Layout.fillWidth: true
                        visible: text !== ""
                        text: window.quickLook.failure
                        textFormat: Text.PlainText
                        elide: Text.ElideRight
                        color: Theme.red
                    }
                }

                Button {
                    text: qsTr("Open")
                    flat: true
                    focusPolicy: Qt.TabFocus
                    onClicked: window.quickLook.open()
                }

                Button {
                    text: qsTr("Save As…")
                    flat: true
                    focusPolicy: Qt.TabFocus
                    onClicked: window.quickLook.saveAs(window)
                }

                Button {
                    text: qsTr("Copy Image")
                    flat: true
                    focusPolicy: Qt.TabFocus
                    onClicked: window.quickLook.copy()
                }
            }
        }

        Rectangle {
            Layout.fillWidth: true
            Layout.preferredHeight: 1
            color: Theme.separator
        }

        WebEngineView {
            id: page

            Layout.fillWidth: true
            Layout.fillHeight: true
            backgroundColor: Theme.window
            settings.javascriptCanAccessClipboard: false
            settings.javascriptCanOpenWindows: false
            settings.localStorageEnabled: false
            settings.localContentCanAccessFileUrls: false
            settings.localContentCanAccessRemoteUrls: false
            settings.pluginsEnabled: false
            settings.pdfViewerEnabled: false
            settings.fullScreenSupportEnabled: false
            settings.navigateOnDropEnabled: false
            settings.errorPageEnabled: false

            webChannel: WebChannel {
                id: channel

                Component.onCompleted: channel.registerObject("port", port)
            }

            PagePictureKeeper {
                view: page
            }

            Component.onCompleted: {
                const made = prototype.instance();
                source.install(made);
                profile = made;
                const host = WebEngine.script();
                host.name = "trestleHost";
                host.injectionPoint = WebEngineScript.DocumentCreation;
                host.worldId = WebEngineScript.MainWorld;
                host.sourceCode = source.hostScript;
                userScripts.insert(host);
            }

            onNavigationRequested: request => {
                if (request.url.toString() !== source.quickLookUrl.toString()) {
                    request.reject();
                }
            }
            onPermissionRequested: permission => permission.deny()
            onContextMenuRequested: request => request.accepted = true
            onRenderProcessTerminated: {
                window.isReady = false;
                window.close();
                Qt.callLater(page.reload);
            }
        }
    }
}
