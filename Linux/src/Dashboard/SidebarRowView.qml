pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// One row of the dashboard's sidebar.
Item {
    id: row

    required property int index
    required property string key
    required property sidebarRow value
    property bool isChosen: false
    property bool hasFocus: false
    // Where a favorite being dragged would go: above with -1, below with 1, and neither with 0.
    property int dropEdge: 0
    readonly property color textColor: hasFocus ? Theme.accentText : Theme.text

    signal chosen
    signal expansionToggled
    signal menuRequested
    // How far down the row a drag of it has gone.
    signal dragged(y: real)
    signal dropped
    signal dragCancelled

    implicitHeight: value.isPlace ? 28 : value.isCaption ? 22 : 30
    opacity: drag.active ? 0.5 : 1
    Accessible.role: value.isPlace ? Accessible.TreeItem : Accessible.Heading
    Accessible.name: value.title
    Accessible.description: value.help
    Accessible.selected: isChosen
    Accessible.onPressAction: row.chosen()

    Label {
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.bottom: parent.bottom
        anchors.leftMargin: 16
        anchors.rightMargin: 16
        anchors.bottomMargin: 4
        visible: !row.value.isPlace
        text: row.value.title
        textFormat: Text.PlainText
        color: Theme.secondaryText
        font.bold: !row.value.isCaption
        font.pointSize: Application.font.pointSize * 0.9
        elide: Text.ElideRight
    }

    Rectangle {
        anchors.fill: parent
        anchors.leftMargin: 8
        anchors.rightMargin: 8
        visible: row.isChosen
        radius: Math.min(6, Theme.radius)
        color: row.hasFocus ? Theme.accent : Theme.selection
    }

    RowLayout {
        anchors.fill: parent
        anchors.leftMargin: row.value.isProject && !row.value.isFavoriteEntry ? 36 : 16
        anchors.rightMargin: 16
        visible: row.value.isPlace
        spacing: 8

        SymbolIcon {
            name: row.value.symbol
            tint: row.hasFocus ? Theme.accentText : Theme.accent
        }

        Label {
            Layout.fillWidth: true
            text: row.value.title
            textFormat: Text.PlainText
            color: row.textColor
            elide: Text.ElideRight
        }

        Loader {
            active: row.value.isRunner && row.value.link !== null && !row.value.link.isConnected
            visible: active

            sourceComponent: RunnerStatusDot {
                link: row.value.link
            }
        }

        Label {
            visible: row.value.count > 0
            text: row.value.count
            color: row.hasFocus ? Theme.accentText : Theme.secondaryText
        }

        SymbolIcon {
            Layout.preferredWidth: 12
            Layout.preferredHeight: 12
            visible: row.value.isRunner
            name: "chevron"
            tint: row.hasFocus ? Theme.accentText : Theme.secondaryText
            rotation: row.value.isExpanded ? 90 : 0

            TapHandler {
                margin: 6
                onTapped: row.expansionToggled()
            }
        }
    }

    Rectangle {
        x: 12
        y: row.dropEdge < 0 ? 0 : parent.height - height
        width: parent.width - 24
        height: 2
        color: Theme.accent
        visible: row.dropEdge !== 0
    }

    ToolTip.text: row.value.isRunner && row.value.link !== null ? row.value.link.statusSummary : row.value.help
    ToolTip.visible: hover.hovered && ToolTip.text !== "" && !drag.active
    ToolTip.delay: 800

    HoverHandler {
        id: hover

        enabled: row.value.isPlace
    }

    TapHandler {
        enabled: row.value.isPlace
        onTapped: row.chosen()
    }

    TapHandler {
        enabled: row.value.isProject || row.value.isRunner
        acceptedButtons: Qt.RightButton
        onTapped: row.menuRequested()
    }

    DragHandler {
        id: drag

        enabled: row.value.isFavoriteEntry
        target: null
        xAxis.enabled: false
        onCentroidChanged: {
            if (active) {
                row.dragged(centroid.position.y);
            }
        }
        onActiveChanged: {
            if (!active) {
                row.dropped();
            }
        }
        onCanceled: row.dragCancelled()
    }
}
