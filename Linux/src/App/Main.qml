import QtQuick

import Trestle

// The app's windows.
QtObject {
    id: root

    required property AppSession session

    property RunnersWindow runners: RunnersWindow {
        session: root.session
        visible: true
    }

    property FirstRunWindow welcome: FirstRunWindow {
        session: root.session
    }

    property Connections firstRunConnections: Connections {
        target: root.session.firstRun

        function onRequested() {
            root.welcome.show();
            root.welcome.raise();
            root.welcome.requestActivate();
        }
    }
}
