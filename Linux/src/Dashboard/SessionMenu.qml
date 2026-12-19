import QtQuick.Controls

import Trestle

// What the selected sessions can have done to them, in the menu bar and on a row alike.
FittedMenu {
    id: sessionMenu

    required property AppActions actions

    CommandItem {
        action: sessionMenu.actions.open
    }

    CommandItem {
        action: sessionMenu.actions.rename
    }

    MenuSeparator {}

    CommandItem {
        action: sessionMenu.actions.pin
    }

    CommandItem {
        action: sessionMenu.actions.markRead
    }

    CommandItem {
        action: sessionMenu.actions.archive
    }

    MenuSeparator {}

    CommandItem {
        action: sessionMenu.actions.copyResume
    }

    CommandItem {
        action: sessionMenu.actions.copyLinks
    }

    MenuSeparator {}

    CommandItem {
        action: sessionMenu.actions.deleteSessions
    }
}
