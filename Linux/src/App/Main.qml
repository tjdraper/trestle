pragma ComponentBehavior: Bound

import QtQuick

import Trestle

// The app's windows.
QtObject {
    id: root

    required property AppSession session

    property Instantiator tabWindows: Instantiator {
        model: root.session.tabs

        delegate: TabWindow {
            session: root.session
        }
    }

    Component.onCompleted: {
        TranscriptPages.sandbox = root.session.transcriptSandbox;
        TranscriptPages.preload();
    }

    property RunnersWindow settings: RunnersWindow {
        session: root.session
    }

    property QuickLookWindow quickLook: QuickLookWindow {
        session: root.session
    }

    property FirstRunWindow welcome: FirstRunWindow {
        session: root.session
    }

    property Connections firstRunConnections: Connections {
        target: root.session.firstRun

        function onRequested() {
            root.session.bringForward(root.welcome);
        }
    }

    property Connections sessionConnections: Connections {
        target: root.session

        function onSettingsRequested(runnerId: string, activationToken: string) {
            if (runnerId !== "") {
                root.settings.page = RunnersWindow.Page.Runner;
            }
            root.session.bringForward(root.settings, activationToken);
        }
    }
}
