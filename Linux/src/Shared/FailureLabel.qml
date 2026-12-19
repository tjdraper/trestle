import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// Why something a person asked for didn't happen, and nothing while there's nothing to say. The
// words can be a runner's, so they're never read as markup.
Label {
    Layout.fillWidth: true
    visible: text !== ""
    textFormat: Text.PlainText
    color: Theme.red
    wrapMode: Text.Wrap
}
