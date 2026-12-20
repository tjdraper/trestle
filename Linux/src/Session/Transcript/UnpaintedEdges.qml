import QtQuick

import Trestle

// Covers what's past the page's last frame. A page draws at a new size a few frames after its view has
// it, and until then Chromium leaves the rest of the view unpainted, which shows whatever its memory
// held: the desktop through the window, or pieces of older frames. Goes over the page, at its size.
Item {
    id: edges

    required property TranscriptPage page
    // The page never scrolls as a whole, so its contents are as big as the view it last drew for.
    readonly property size drawn: page?.contentsSize ?? Qt.size(0, 0)
    readonly property bool isBehind: uncovered.width !== drawn.width || uncovered.height !== drawn.height
    property size uncovered: Qt.size(0, 0)
    // What was drawn at the last few frames, oldest first.
    property var recent: []

    function smallest(sizes: var): size {
        return Qt.size(Math.min(...sizes.map(each => each.width)), Math.min(...sizes.map(each => each.height)));
    }

    visible: page !== null
    // A tab moved to another window brings a page that has drawn already.
    onPageChanged: uncovered = page?.contentsSize ?? Qt.size(0, 0)
    onDrawnChanged: uncovered = smallest([uncovered, drawn])
    onIsBehindChanged: recent = [uncovered, uncovered]

    // The page tells its size a frame or two before that frame is in the window.
    FrameAnimation {
        running: edges.visible && edges.isBehind
        onTriggered: {
            edges.recent = edges.recent.concat(edges.drawn).slice(-3);
            edges.uncovered = edges.smallest(edges.recent);
        }
    }

    Rectangle {
        x: edges.uncovered.width
        width: Math.max(0, edges.width - x)
        height: edges.height
        color: Theme.content
    }

    Rectangle {
        y: edges.uncovered.height
        width: edges.width
        height: Math.max(0, edges.height - y)
        color: Theme.content
    }
}
