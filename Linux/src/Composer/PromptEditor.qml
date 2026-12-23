pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls

import Trestle

// The composer's text, with the prompt's Markdown highlighted as it's typed. It grows with its text up to
// a dozen lines, then scrolls. It draws the composer's own document, so the text outlasts it.
ScrollView {
    id: view

    required property Composer composer
    required property int textSize
    required property bool usesSmartPunctuation
    readonly property PromptDocument prompt: composer.prompt
    property alias textArea: editor
    // Room each side of the text for the box behind a code block or a quote.
    readonly property int boxInset: 8
    readonly property int smallest: 2
    readonly property int tallest: 12

    // Goes behind the lines from `start` to `end` in the text.
    component LinesBox: Rectangle {
        required property var modelData
        // Read so a change of width or text places it again.
        readonly property real laidOut: editor.width + editor.contentHeight
        readonly property rect first: laidOut >= 0 ? editor.positionToRectangle(modelData.start) : Qt.rect(0, 0, 0, 0)
        readonly property rect last: laidOut >= 0 ? editor.positionToRectangle(modelData.end) : Qt.rect(0, 0, 0, 0)

        y: first.y - 2
        width: editor.width
        height: last.y + last.height - first.y + 4
        color: Theme.fill
    }

    function focusEditor() {
        editor.forceActiveFocus();
    }

    // A break typed as a plain line break, where Qt's own Shift+Return would put in another character.
    function addLine() {
        if (!typeSmartly("\n")) {
            prompt.insert(editor.selectionStart, editor.selectionEnd, "\n");
        }
    }

    function pasteAnything() {
        if (!composer.paste()) {
            editor.paste();
        }
    }

    function typeSmartly(text: string): bool {
        return usesSmartPunctuation && !editor.readOnly && prompt.typeSmartly(editor.selectionStart, editor.selectionEnd, text);
    }

    // Keys such as Backspace and Tab carry control characters as their text.
    function typesText(event: var): bool {
        const isCommand = event.modifiers & (Qt.ControlModifier | Qt.AltModifier | Qt.MetaModifier);
        return !isCommand && event.text >= " " && event.text !== "\x7f";
    }

    // Answers whether the box took the key.
    function take(event: var): bool {
        if (typesText(event)) {
            return typeSmartly(event.text);
        }
        const modifiers = event.modifiers & ~Qt.KeypadModifier;
        switch (event.key) {
        case Qt.Key_Return:
        case Qt.Key_Enter:
            if (modifiers === Qt.ShiftModifier) {
                addLine();
            } else if (modifiers === Qt.AltModifier) {
                if (!composer.handle(Composer.SendStopping)) {
                    addLine();
                }
            } else if (modifiers === Qt.NoModifier || modifiers === Qt.ControlModifier) {
                if (modifiers === Qt.ControlModifier) {
                    composer.send();
                } else if (!composer.handle(Composer.Send)) {
                    addLine();
                }
            } else {
                return false;
            }
            return true;
        case Qt.Key_Escape:
            return composer.handle(Composer.Escape);
        case Qt.Key_Up:
            return modifiers === Qt.NoModifier && composer.handle(Composer.Up);
        case Qt.Key_Down:
            return modifiers === Qt.NoModifier && composer.handle(Composer.Down);
        case Qt.Key_Right:
            return modifiers === Qt.NoModifier && composer.handle(Composer.Right);
        case Qt.Key_Tab:
            return modifiers === Qt.NoModifier && composer.handle(Composer.Tab);
        default:
            if (event.matches(StandardKey.Paste)) {
                pasteAnything();
                return true;
            }
            return false;
        }
    }

    implicitHeight: Math.ceil(Math.min(Math.max(editor.contentHeight, metrics.height * smallest), metrics.height * tallest))
    contentWidth: availableWidth

    FontMetrics {
        id: metrics

        font: editor.font
    }

    TextArea {
        id: editor

        padding: 0
        leftPadding: view.boxInset
        rightPadding: view.boxInset
        color: Theme.text
        selectionColor: Theme.accent
        selectedTextColor: Theme.accentText
        wrapMode: TextEdit.Wrap
        textFormat: TextEdit.PlainText
        selectByMouse: true
        persistentSelection: true
        font.pixelSize: view.textSize
        readOnly: view.composer.isHeld
        Accessible.name: qsTr("Prompt")
        Component.onCompleted: {
            view.prompt.attach(textDocument, font);
            view.prompt.setColors(Theme.roles);
            cursorPosition = view.prompt.caret;
        }
        onCursorPositionChanged: view.prompt.caret = cursorPosition
        Keys.onPressed: event => event.accepted = view.take(event)
        // Tab goes to the next control only when the box has no use for it.
        KeyNavigation.priority: KeyNavigation.AfterItem

        background: null

        // Behind the text. Not the background, which a scroll view holds still while the text scrolls.
        Item {
            anchors.fill: parent
            z: -1

            Repeater {
                model: view.prompt.codeBlocks

                delegate: LinesBox {
                    border.color: Theme.separator
                    radius: 5
                }
            }

            Repeater {
                model: view.prompt.quotes

                delegate: LinesBox {
                    Rectangle {
                        width: 3
                        height: parent.height
                        color: Theme.accent
                    }
                }
            }
        }

        Connections {
            target: view.prompt

            function onSelectionRequested(start: int, end: int) {
                editor.forceActiveFocus();
                if (start === end) {
                    editor.cursorPosition = start;
                } else {
                    editor.select(start, end);
                }
            }
        }

        Connections {
            target: Theme

            function onChanged() {
                view.prompt.setColors(Theme.roles);
            }
        }

        // The suggested prompt or the placeholder while the box is empty, and a completed command's hint
        // after its name.
        Row {
            x: view.composer.commandHint === "" ? view.boxInset : editor.cursorRectangle.x
            width: editor.width - x - view.boxInset
            spacing: 8
            visible: view.composer.isEmpty && editor.preeditText === "" || view.composer.commandHint !== ""

            Label {
                width: Math.min(implicitWidth, parent.width - (tabKey.visible ? tabKey.width + 8 : 0))
                text: view.composer.commandHint || view.composer.suggestion || view.composer.placeholder
                textFormat: Text.PlainText
                color: Theme.tertiaryText
                font.pixelSize: view.textSize
                elide: Text.ElideRight
                maximumLineCount: 1
            }

            // Tells a suggestion from the placeholder, and that it can be taken.
            Label {
                id: tabKey

                visible: view.composer.isEmpty && view.composer.suggestion !== ""
                leftPadding: 5
                rightPadding: 5
                text: qsTr("Tab")
                color: Theme.secondaryText
                font.pixelSize: view.textSize * 0.85

                background: Rectangle {
                    color: "transparent"
                    border.color: Theme.separator
                    radius: 4
                }
            }
        }
    }
}
