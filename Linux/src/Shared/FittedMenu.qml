import QtQuick.Controls

import Trestle

// Qt Quick's Menu keeps the style's width rather than fitting its items, which would cut off a
// command's shortcut.
Menu {
    width: {
        let widest = implicitWidth;
        for (let i = 0; i < count; ++i) {
            const item = itemAt(i);
            if (item !== null && item.visible) {
                widest = Math.max(widest, item.implicitWidth + leftPadding + rightPadding);
            }
        }
        return widest;
    }

    delegate: CommandItem {}
}
