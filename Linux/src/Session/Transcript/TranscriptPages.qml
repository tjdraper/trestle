pragma Singleton
pragma ComponentBehavior: Bound

import QtQuick
import QtWebEngine

import Trestle

// Loads a transcript page before the tab that needs it. Loading one takes most of the 300 ms a session
// has to open in (§10 of the plan), so one waits, hidden, for the next tab.
QtObject {
    id: pages

    property TranscriptPage waiting: null
    property TranscriptSandbox sandbox: null
    property TranscriptSource source: TranscriptSource {}
    // Off the record, since it has no storage name, so nothing of a session is written to the disk.
    property WebEngineProfilePrototype prototype: WebEngineProfilePrototype {}
    // Made with the first page, since the prototype has none to give while this is still being created.
    property WebEngineProfile profile: null

    property Component pageComponent: Component {
        TranscriptPage {
            source: pages.source
            sandbox: pages.sandbox
            profile: pages.profile
        }
    }

    // A moment later, so it doesn't compete with the tab drawing its session.
    property Timer preloading: Timer {
        interval: 1000
        onTriggered: pages.preload()
    }

    // Loads a page to wait for the next tab, unless one is waiting already.
    function preload() {
        if (profile === null) {
            profile = prototype.instance();
            source.install(profile);
        }
        if (waiting === null) {
            waiting = pageComponent.createObject(null) as TranscriptPage;
        }
    }

    function give(bridge: TranscriptBridge) {
        if (waiting?.hasEnded) {
            waiting.destroy();
            waiting = null;
        }
        preload();
        const page = waiting;
        waiting = null;
        page.bridge = bridge;
        bridge.takePage(page, page.wasReady);
        preloading.restart();
    }
}
