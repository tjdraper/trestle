pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// A form's questions, one card at a time, with a step per question above them and a summary to submit
// from at the end. Picking a single choice moves to the next card. A form of one question is a single
// card that submits.
ColumnLayout {
    id: cards

    required property FormAnswers answers
    // Whether its shortcuts work, which only the tab in front takes.
    required property bool isFront
    readonly property var questions: answers.questions
    readonly property bool isSingle: questions.length === 1
    readonly property int card: isSingle ? 0 : answers.card
    readonly property bool isSummary: !isSingle && card >= questions.length
    property int revision: 0

    signal submitted
    signal skipped

    spacing: 10

    Connections {
        target: cards.answers

        function onChanged() {
            ++cards.revision;
        }
    }

    // After a moment, so the pick shows before the card changes, and only if the person is still on it.
    Timer {
        id: advance

        property int from: -1

        interval: 250
        onTriggered: {
            if (cards.answers.card === from) {
                cards.answers.card = from + 1;
            }
        }
    }

    Instantiator {
        model: 9

        delegate: Shortcut {
            required property int index

            sequence: "Alt+" + (index + 1)
            enabled: cards.isFront && !cards.isSummary
            onActivated: (cardLoader.item as QuestionCard)?.pick(index)
        }
    }

    Flow {
        Layout.fillWidth: true
        visible: !cards.isSingle
        spacing: 6

        Repeater {
            model: cards.questions.length + 1

            delegate: AbstractButton {
                id: step

                required property int index
                readonly property bool isReview: index === cards.questions.length
                readonly property bool isCurrent: index === cards.card
                readonly property bool isAnswered: cards.revision >= 0 && !isReview && cards.answers.summary(index) !== ""

                padding: 5
                leftPadding: 9
                rightPadding: 9
                text: isReview ? qsTr("Review") : cards.questions[index].header || qsTr("Question %1").arg(index + 1)
                Accessible.role: Accessible.PageTab
                Accessible.name: text
                Accessible.selected: isCurrent
                onClicked: cards.answers.card = index

                background: Rectangle {
                    radius: height / 2
                    color: step.isCurrent || step.hovered ? Theme.fill : "transparent"
                    border.color: step.isCurrent ? Theme.accent : Theme.separator
                }

                contentItem: Row {
                    spacing: 5

                    SymbolIcon {
                        anchors.verticalCenter: parent.verticalCenter
                        width: 11
                        height: 11
                        visible: step.isAnswered
                        name: "check"
                        tint: Theme.green
                    }

                    Label {
                        text: step.text
                        textFormat: Text.PlainText
                        color: step.isCurrent ? Theme.accent : Theme.text
                    }
                }
            }
        }
    }

    Rectangle {
        Layout.fillWidth: true
        implicitHeight: Math.min(340, page.implicitHeight + 24)
        color: Theme.content
        border.color: Theme.separator
        radius: Math.min(8, Theme.radius)

        ScrollView {
            id: scroll

            anchors.fill: parent
            anchors.margins: 12
            contentWidth: availableWidth

            ColumnLayout {
                id: page

                width: scroll.availableWidth

                Loader {
                    id: cardLoader

                    // Made again for each card, so a field starts with its own answer.
                    readonly property int card: cards.card

                    Layout.fillWidth: true
                    visible: !cards.isSummary
                    onCardChanged: reload()
                    Component.onCompleted: reload()

                    function reload() {
                        sourceComponent = null;
                        if (!cards.isSummary) {
                            sourceComponent = cardComponent;
                        }
                    }
                }

                Label {
                    visible: cards.isSummary
                    text: qsTr("Review your answers")
                    color: Theme.text
                    font.bold: true
                }

                Repeater {
                    model: cards.isSummary ? cards.questions.length : 0

                    delegate: AbstractButton {
                        id: answered

                        required property int index
                        readonly property string answer: cards.revision >= 0 ? cards.answers.summary(index) : ""

                        Layout.fillWidth: true
                        padding: 6
                        text: cards.questions[index].text
                        Accessible.name: text
                        ToolTip.text: qsTr("Change this answer")
                        ToolTip.visible: hovered
                        ToolTip.delay: 600
                        onClicked: cards.answers.card = index

                        background: Rectangle {
                            radius: Math.min(6, Theme.radius)
                            color: answered.hovered || answered.visualFocus ? Theme.fill : "transparent"
                        }

                        contentItem: RowLayout {
                            TwoLines {
                                first: answered.answer !== "" ? answered.answer : cards.answers.needsAnswer(answered.index) ? qsTr("Not answered") : qsTr("Left blank")
                                second: answered.text
                            }

                            SymbolIcon {
                                name: "chevron"
                                tint: Theme.tertiaryText
                            }
                        }
                    }
                }
            }
        }
    }

    Component {
        id: cardComponent

        QuestionCard {
            answers: cards.answers
            number: cards.card
            question: cards.questions[cards.card]
            onPicked: {
                if (!cards.isSingle) {
                    advance.from = number;
                    advance.restart();
                }
            }
        }
    }

    RowLayout {
        Layout.fillWidth: true
        spacing: 8

        Button {
            text: qsTr("Skip")
            ToolTip.text: qsTr("Skip the questions. The agent is told you skipped them.")
            ToolTip.visible: hovered
            ToolTip.delay: 600
            onClicked: cards.skipped()

            Shortcut {
                sequence: "Escape"
                enabled: cards.isFront
                onActivated: cards.skipped()
            }
        }

        Label {
            Layout.fillWidth: true
            visible: cards.isSummary && cards.answers.unanswered > 0
            text: cards.answers.unanswered === 1 ? qsTr("1 question needs an answer") : qsTr("%1 questions need an answer").arg(cards.answers.unanswered)
            color: Theme.secondaryText
        }

        Item {
            Layout.fillWidth: true
        }

        Button {
            visible: !cards.isSingle
            text: qsTr("Back")
            enabled: cards.card > 0
            ToolTip.text: qsTr("Previous question (Ctrl+[)")
            ToolTip.visible: hovered
            ToolTip.delay: 600
            onClicked: cards.answers.card = cards.card - 1

            Shortcut {
                sequence: "Ctrl+["
                enabled: cards.isFront && !cards.isSingle
                onActivated: cards.answers.card = cards.card - 1
            }
        }

        Button {
            visible: !cards.isSingle && !cards.isSummary
            text: cards.card === cards.questions.length - 1 ? qsTr("Review") : qsTr("Next")
            ToolTip.text: qsTr("Next question (Ctrl+])")
            ToolTip.visible: hovered
            ToolTip.delay: 600
            onClicked: cards.answers.card = cards.card + 1

            Shortcut {
                sequence: "Ctrl+]"
                enabled: cards.isFront && !cards.isSingle
                onActivated: cards.answers.card = cards.card + 1
            }
        }

        Button {
            visible: cards.isSingle || cards.isSummary
            text: qsTr("Submit")
            highlighted: true
            enabled: cards.answers.unanswered === 0
            onClicked: cards.submitted()

            Shortcut {
                sequences: ["Return", "Enter"]
                enabled: cards.isFront && (cards.isSingle || cards.isSummary) && cards.answers.unanswered === 0
                onActivated: cards.submitted()
            }
        }
    }
}
