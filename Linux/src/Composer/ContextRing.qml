pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts
import QtQuick.Shapes

import Trestle

// How full the session's context window is, as a small ring. Hovering shows the percentage, and clicking
// opens the numbers, with the session's command to compact its context.
AbstractButton {
    id: ring

    required property Composer composer
    readonly property contextFullness fullness: composer.context
    readonly property color tint: fullness.fraction < 0.6 ? Theme.green : fullness.fraction < 0.85 ? Theme.yellow : Theme.red

    implicitWidth: 24
    implicitHeight: 24
    visible: fullness.isKnown
    focusPolicy: Qt.TabFocus
    Accessible.name: qsTr("Context: %1 used").arg(fullness.percent)
    ToolTip.text: qsTr("Context: %1 used").arg(fullness.percent)
    ToolTip.visible: hovered && !details.visible
    ToolTip.delay: 400
    onClicked: details.visible ? details.close() : details.open()

    background: Rectangle {
        radius: Math.min(6, Theme.radius)
        color: ring.hovered || ring.visualFocus ? Theme.fill : "transparent"
    }

    contentItem: Item {
        Shape {
            anchors.centerIn: parent
            width: 15
            height: 15
            preferredRendererType: Shape.CurveRenderer

            ShapePath {
                strokeColor: Theme.separator
                strokeWidth: 2.5
                fillColor: "transparent"

                PathAngleArc {
                    centerX: 7.5
                    centerY: 7.5
                    radiusX: 6
                    radiusY: 6
                    sweepAngle: 360
                }
            }

            ShapePath {
                strokeColor: ring.tint
                strokeWidth: 2.5
                capStyle: ShapePath.RoundCap
                fillColor: "transparent"

                PathAngleArc {
                    centerX: 7.5
                    centerY: 7.5
                    radiusX: 6
                    radiusY: 6
                    startAngle: -90
                    sweepAngle: 360 * ring.fullness.fraction
                }
            }
        }
    }

    Popup {
        id: details

        // A press on the button leaves it open for the click to close.
        closePolicy: Popup.CloseOnEscape | Popup.CloseOnPressOutsideParent
        y: -height - 6
        width: 320
        padding: 16

        background: Rectangle {
            color: Theme.window
            border.color: Theme.separator
            radius: Math.min(10, Theme.radius)
        }

        contentItem: ColumnLayout {
            spacing: 12

            RowLayout {
                Layout.fillWidth: true

                Label {
                    Layout.fillWidth: true
                    text: qsTr("Context Window")
                    color: Theme.secondaryText
                    font.bold: true
                }

                Label {
                    text: ring.fullness.amount
                    color: Theme.text
                }
            }

            Rectangle {
                id: track

                Layout.fillWidth: true
                implicitHeight: 6
                radius: 3
                color: Theme.fill

                Rectangle {
                    width: track.width * ring.fullness.fraction
                    height: parent.height
                    radius: 3
                    color: ring.tint
                }
            }

            Label {
                visible: text !== ""
                text: ring.fullness.cost
                color: Theme.secondaryText
            }

            Button {
                Layout.alignment: Qt.AlignRight
                visible: ring.composer.canCompact
                text: qsTr("Compact")
                onClicked: {
                    details.close();
                    ring.composer.run("compact");
                }
            }
        }
    }
}
