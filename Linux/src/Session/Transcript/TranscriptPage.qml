import QtQuick
import QtWebChannel
import QtWebEngine

import Trestle

// The transcript's web page (§10 of the plan). It loads only the bundle, never leaves it, and reaches
// the app through one port that only takes messages.
WebEngineView {
    id: page

    required property TranscriptSource source
    required property TranscriptSandbox sandbox
    // The session's, once a tab has taken the page.
    property TranscriptBridge bridge: null
    // It said it's ready before a tab took it.
    property bool wasReady: false
    // Its process ended before a tab took it.
    property bool hasEnded: false

    signal menuRequested(point position, string selectedText, url linkUrl)

    backgroundColor: Theme.content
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
    settings.focusOnNavigationEnabled: false

    webChannel: WebChannel {
        id: channel

        Component.onCompleted: channel.registerObject("port", port)
    }

    TranscriptPort {
        id: port

        onPosted: message => {
            if (page.bridge !== null) {
                page.bridge.receive(message);
            } else if (JSON.parse(message).type === "ready") {
                page.wasReady = true;
            }
        }
    }

    PagePictureKeeper {
        view: page
    }

    Component.onCompleted: {
        const host = WebEngine.script();
        host.name = "trestleHost";
        host.injectionPoint = WebEngineScript.DocumentCreation;
        host.worldId = WebEngineScript.MainWorld;
        host.sourceCode = source.hostScript;
        userScripts.insert(host);
        url = source.url;
    }

    // Links reach the app through the page's messages instead.
    onNavigationRequested: request => {
        if (request.url.toString() !== source.url.toString()) {
            request.reject();
        }
    }
    onPermissionRequested: permission => permission.deny()
    // Qt doesn't pass renderProcessPidChanged on to QML, though the property is current once the page
    // has loaded.
    onLoadingChanged: loadingInfo => {
        if (loadingInfo.status === WebEngineView.LoadSucceededStatus) {
            sandbox?.check(renderProcessPid);
        }
    }
    onRenderProcessTerminated: {
        hasEnded = true;
        page.bridge?.pageEnded();
    }
    onContextMenuRequested: request => {
        request.accepted = true;
        menuRequested(request.position, request.selectedText, request.linkUrl);
    }

    Connections {
        target: page.bridge

        function onScriptReady(script: string) {
            page.runJavaScript(script);
        }

        function onReloadNeeded() {
            // From the event loop, since a page whose process just ended can't load yet.
            Qt.callLater(page.reload);
        }
    }
}
