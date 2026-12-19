pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Shapes

import Trestle

// A small drawing in the theme's colors, in place of one of the Mac's SF Symbols. Drawn on a square
// of 16 by 16.
Item {
    id: symbol

    property string name
    property color tint: Theme.secondaryText
    readonly property var solid: ["dot", "warning"]
    readonly property var paths: ({
            tray: "M2 9 L4 3 H12 L14 9 V13 H2 Z M2 9 H5.5 L6.5 11 H9.5 L10.5 9 H14",
            bell: "M3 12 H13 L11.8 10.2 V7 A3.8 3.8 0 0 0 4.2 7 V10.2 Z M6.8 14 H9.2 M8 3.2 V2",
            pin: "M5.5 2 H10.5 L9.8 6.5 L12 9 H4 L6.2 6.5 Z M8 9 V14",
            archive: "M2 3 H14 V6 H2 Z M3 6 V13 H13 V6 M6.5 9 H9.5",
            computer: "M2 3 H14 V11 H2 Z M6 14 H10 M8 11 V14",
            server: "M2.5 2.5 H13.5 V7 H2.5 Z M2.5 9 H13.5 V13.5 H2.5 Z M5 4.8 H5.5 M5 11.2 H5.5",
            folder: "M2 13 V3.5 H6.2 L7.8 5.5 H14 V13 Z",
            search: "M7 2.5 A4.5 4.5 0 1 1 6.99 2.5 M10.3 10.3 L14 14",
            filter: "M2 4 H14 M4.5 8 H11.5 M7 12 H9",
            sidebar: "M2 3 H14 V13 H2 Z M6.5 3 V13",
            compose: "M8 3 H3 V13 H13 V8 M6.5 9.5 L7 7.5 L12.5 2 L14 3.5 L8.5 9 Z",
            chevron: "M6 3.5 L10.5 8 L6 12.5",
            up: "M8 13 V4 M4 7.5 L8 3.5 L12 7.5",
            plus: "M8 3 V13 M3 8 H13",
            cross: "M4 4 L12 12 M12 4 L4 12",
            working: "M8 1.8 A6.2 6.2 0 1 1 7.99 1.8 M5 8 H5.2 M7.9 8 H8.1 M10.8 8 H11",
            hand: "M5 9 V4.2 A1 1 0 0 1 7 4.2 V7.5 M7 7.5 V2.8 A1 1 0 0 1 9 2.8 V7.5 M9 7.5 V4 A1 1 0 0 1 11 4 V9 M11 9 V6.5 A1 1 0 0 1 13 6.5 V10 A4.2 4.2 0 0 1 8.8 14.2 A5 5 0 0 1 4.6 12 L2.6 9 A1 1 0 0 1 4.2 7.9 L5 9",
            terminal: "M2 3 H14 V13 H2 Z M4.5 6 L6.8 8 L4.5 10 M8 10.5 H11",
            warning: "M8 2 L14.5 13.5 H1.5 Z",
            dot: "M8 4.5 A3.5 3.5 0 1 1 7.99 4.5 Z"
        })

    implicitWidth: 16
    implicitHeight: 16

    Shape {
        width: 16
        height: 16
        anchors.centerIn: parent
        scale: Math.min(symbol.width, symbol.height) / 16
        preferredRendererType: Shape.CurveRenderer

        ShapePath {
            strokeColor: symbol.tint
            strokeWidth: 1.3
            capStyle: ShapePath.RoundCap
            joinStyle: ShapePath.RoundJoin
            fillColor: symbol.solid.includes(symbol.name) ? symbol.tint : "transparent"

            PathSvg {
                path: symbol.paths[symbol.name] ?? ""
            }
        }
    }
}
