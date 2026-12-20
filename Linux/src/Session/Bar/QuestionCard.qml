pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// One question: its text in full, and a row per choice with what the agent said about it.
ColumnLayout {
    id: card

    required property FormAnswers answers
    required property int number
    required property formQuestion question
    // Goes up with every answer, for the rows to read theirs again.
    property int revision: 0

    // A single choice was picked, which moves on to the next card.
    signal picked

    function pick(choice: int) {
        if (choice < question.choices.length) {
            answers.pick(number, choice);
            if (!question.isMultiple) {
                picked();
            }
        } else if (question.takesOther) {
            answers.chooseOther(number);
            if (answers.isChoosingOther(number)) {
                other.forceActiveFocus();
            }
        }
    }

    spacing: 6

    Connections {
        target: card.answers

        function onChanged() {
            ++card.revision;
        }
    }

    Label {
        Layout.fillWidth: true
        text: card.question.text
        textFormat: Text.PlainText
        color: Theme.text
        font.bold: true
        wrapMode: Text.Wrap
    }

    Label {
        visible: card.question.isMultiple
        text: qsTr("Choose any that apply.")
        color: Theme.secondaryText
    }

    Repeater {
        model: card.question.choices.length + (card.question.takesOther ? 1 : 0)

        delegate: AbstractButton {
            id: row

            required property int index
            readonly property bool isOther: index === card.question.choices.length
            readonly property bool isOn: card.revision >= 0 && (isOther ? card.answers.isChoosingOther(card.number) : card.answers.isPicked(card.number, index))

            Layout.fillWidth: true
            padding: 6
            text: isOther ? qsTr("Something else…") : card.question.choices[index].title
            Accessible.role: card.question.isMultiple ? Accessible.CheckBox : Accessible.RadioButton
            Accessible.name: text
            Accessible.checked: isOn
            onClicked: card.pick(index)

            background: Rectangle {
                radius: Math.min(6, Theme.radius)
                color: row.isOn ? Theme.selection : row.hovered || row.visualFocus ? Theme.fill : "transparent"
            }

            contentItem: RowLayout {
                spacing: 10

                SymbolIcon {
                    Layout.alignment: Qt.AlignTop
                    Layout.topMargin: 2
                    name: card.question.isMultiple ? (row.isOn ? "checked" : "square") : row.isOn ? "picked" : "circle"
                    tint: row.isOn ? Theme.accent : Theme.secondaryText
                }

                TwoLines {
                    first: row.text
                    second: row.isOther ? "" : card.question.choices[row.index].detail
                }

                Label {
                    visible: row.index < 9
                    text: qsTr("Alt+%1").arg(row.index + 1)
                    color: Theme.tertiaryText
                    font.pointSize: Application.font.pointSize * 0.85
                }
            }
        }
    }

    TextField {
        id: other

        Layout.fillWidth: true
        Layout.leftMargin: 30
        visible: card.revision >= 0 && card.question.takesOther && card.answers.isChoosingOther(card.number)
        placeholderText: qsTr("Your answer")
        Component.onCompleted: text = card.answers.otherText(card.number)
        onTextEdited: card.answers.setOtherText(card.number, text)
    }

    TextField {
        Layout.fillWidth: true
        visible: card.question.isText || card.question.isNumber
        placeholderText: card.question.isText ? qsTr("Your answer") : qsTr("A number")
        Component.onCompleted: text = card.answers.typed(card.number)
        onTextEdited: card.answers.type(card.number, text)
    }

    CheckBox {
        visible: card.question.isToggle
        text: qsTr("Yes")
        checked: card.revision >= 0 && card.answers.isOn(card.number)
        onToggled: card.answers.setOn(card.number, checked)
    }
}
