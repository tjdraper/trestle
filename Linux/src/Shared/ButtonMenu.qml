import QtQuick.Controls

// A menu inside the button that shows it. A press on the button leaves it open for the click to close,
// where any other menu closes at the press and the click opens it again.
FittedMenu {
    closePolicy: Popup.CloseOnEscape | Popup.CloseOnPressOutsideParent

    function toggle() {
        if (visible) {
            close();
        } else {
            open();
        }
    }
}
