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
    property real strokeWidth: 1.3
    readonly property var solid: ["dot", "warning", "stop"]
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
            down: "M8 3 V12 M4 8.5 L8 12.5 L12 8.5",
            file: "M4 1.8 H9.5 L12.5 5 V14.2 H4 Z M9.2 2 V5.3 H12.3",
            stop: "M4.5 4.5 H11.5 V11.5 H4.5 Z",
            instead: "M3 10 A4.5 4.5 0 0 1 11.8 8.6 M12.8 5.2 L12 8.9 L8.4 8.2",
            check: "M3 8.5 L6.5 12 L13 4.5",
            circle: "M8 2 A6 6 0 1 1 7.99 2 Z",
            picked: "M8 2 A6 6 0 1 1 7.99 2 Z M8 6 A2 2 0 1 1 7.99 6 Z M8 7.5 V8.5",
            square: "M3 3 H13 V13 H3 Z",
            checked: "M3 3 H13 V13 H3 Z M5 8.2 L7.2 10.4 L11 5.8",
            hourglass: "M4 2 H12 M4 14 H12 M5 2 C5 6 11 10 11 14 M11 2 C11 6 5 10 5 14",
            question: "M2 3 H14 V11.5 H8.5 L5.5 14.2 V11.5 H2 Z M6.4 6 A1.7 1.7 0 1 1 8 7.9 V8.4 M8 9.9 V10",
            person: "M8 2.2 A2.7 2.7 0 1 1 7.99 2.2 M2.8 13.8 A5.2 5.2 0 0 1 13.2 13.8",
            paperclip: "M12.5 7 L7.4 12.1 A2.9 2.9 0 0 1 3.3 8 L8.8 2.6 A2 2 0 0 1 11.6 5.4 L6.4 10.6 A0.9 0.9 0 0 1 5.1 9.3 L9.6 4.8",
            cursor: "M6 2.5 H7 A1 1 0 0 1 8 3.5 A1 1 0 0 1 9 2.5 H10 M8 3.5 V12.5 M6 13.5 H7 A1 1 0 0 0 8 12.5 A1 1 0 0 0 9 13.5 H10",
            letters: "M1.8 12 L5 4 L8.2 12 M2.9 9.3 H7.1 M11.7 7.5 A2.2 2.2 0 1 1 11.69 7.5 M13.9 7.4 V12",
            bold: "M4.8 3 H8.6 A2.4 2.4 0 0 1 8.6 7.8 H4.8 Z M4.8 7.8 H9.2 A2.6 2.6 0 0 1 9.2 13 H4.8 Z",
            italic: "M7 3 H11.5 M4.5 13 H9 M9.3 3 L6.7 13",
            code: "M4.5 5 L1.5 8 L4.5 11 M11.5 5 L14.5 8 L11.5 11 M9.3 3.5 L6.7 12.5",
            codeBlock: "M2 4 A2 2 0 0 1 4 2 H12 A2 2 0 0 1 14 4 V12 A2 2 0 0 1 12 14 H4 A2 2 0 0 1 2 12 Z M7 4.8 C5.6 4.8 6.6 8 4.8 8 C6.6 8 5.6 11.2 7 11.2 M9 4.8 C10.4 4.8 9.4 8 11.2 8 C9.4 8 10.4 11.2 9 11.2",
            bullets: "M6 3.5 H14 M6 8 H14 M6 12.5 H14 M2.5 3.2 A0.3 0.3 0 1 1 2.49 3.2 M2.5 7.7 A0.3 0.3 0 1 1 2.49 7.7 M2.5 12.2 A0.3 0.3 0 1 1 2.49 12.2",
            numbers: "M6.5 3.5 H14 M6.5 8 H14 M6.5 12.5 H14 M1.8 2.6 L2.9 1.9 V5 M1.7 6.9 A1 1 0 0 1 3.7 7 C3.7 7.8 1.7 8.6 1.7 9.5 H3.8 M1.8 11.2 H3.6 L2.6 12.4 A1 1 0 1 1 1.7 14",
            quote: "M2.5 3 V13 M6 3.5 H14 M6 8 H14 M6 12.5 H11",
            link: "M6.6 9.4 L9.4 6.6 M7.3 4.9 L9 3.2 A2.7 2.7 0 0 1 12.8 7 L11.1 8.7 M8.7 11.1 L7 12.8 A2.7 2.7 0 0 1 3.2 9 L4.9 7.3",
            disclose: "M4 6 L8 10 L12 6",
            minus: "M3 8 H13",
            plus: "M8 3 V13 M3 8 H13",
            cross: "M4 4 L12 12 M12 4 L4 12",
            working: "M8 1.8 A6.2 6.2 0 1 1 7.99 1.8 M5 8 H5.2 M7.9 8 H8.1 M10.8 8 H11",
            hand: "M5 9 V4.2 A1 1 0 0 1 7 4.2 V7.5 M7 7.5 V2.8 A1 1 0 0 1 9 2.8 V7.5 M9 7.5 V4 A1 1 0 0 1 11 4 V9 M11 9 V6.5 A1 1 0 0 1 13 6.5 V10 A4.2 4.2 0 0 1 8.8 14.2 A5 5 0 0 1 4.6 12 L2.6 9 A1 1 0 0 1 4.2 7.9 L5 9",
            terminal: "M2 3 H14 V13 H2 Z M4.5 6 L6.8 8 L4.5 10 M8 10.5 H11",
            lock: "M4 7.5 H12 V14 H4 Z M5.8 7.5 V5.2 A2.2 2.2 0 0 1 10.2 5.2 V7.5",
            plug: "M5.5 2 V5 M10.5 2 V5 M3.5 5 H12.5 V7.5 A4.5 4.5 0 0 1 3.5 7.5 Z M8 12 V14.5",
            refresh: "M13 8 A5 5 0 1 1 11.5 4.4 M12 1.8 V4.6 H9.2",
            gauge: "M2.6 11.5 A6 6 0 1 1 13.4 11.5 M8 10 L10.8 6.2",
            power: "M8 2 V7.5 M5 4.2 A5 5 0 1 0 11 4.2",
            shield: "M8 1.8 L13 3.8 V7.8 C13 10.8 10.8 13.2 8 14.2 C5.2 13.2 3 10.8 3 7.8 V3.8 Z M8 5.2 V8.6 M8 10.8 V11",
            alert: "M8 2 L14.5 13.5 H1.5 Z M8 6.3 V9.4 M8 11.4 V11.5",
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
            strokeWidth: symbol.strokeWidth
            capStyle: ShapePath.RoundCap
            joinStyle: ShapePath.RoundJoin
            fillColor: symbol.solid.includes(symbol.name) ? symbol.tint : "transparent"

            PathSvg {
                path: symbol.paths[symbol.name] ?? ""
            }
        }
    }
}
