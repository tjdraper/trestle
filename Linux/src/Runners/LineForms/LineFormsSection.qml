pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// Forms the runner's agents ask outside any session, such as an MCP server's login, answered here
// since no tab shows them. A URL form's whole address shows, and it opens only when the person
// chooses to (spec §10).
ColumnLayout {
    id: section

    required property RunnerLink link

    Layout.fillWidth: true
    visible: section.link.lineForms.hasForms
    spacing: 20

    Repeater {
        model: section.link.lineForms.forms

        delegate: FormSection {
            id: formCard

            required property LineForm modelData
            readonly property int count: modelData.answers.questions.length

            heading: qsTr("%1 needs you").arg(modelData.lineName)

            RowLayout {
                Layout.fillWidth: true
                spacing: 10

                SymbolIcon {
                    Layout.alignment: Qt.AlignTop
                    name: "question"
                    tint: Theme.orange
                }

                TwoLines {
                    first: formCard.modelData.isUrl ? qsTr("The agent asks you to open a page") : formCard.count === 1 ? qsTr("The agent has a question") : qsTr("The agent has %1 questions").arg(formCard.count)
                    second: formCard.modelData.message
                }
            }

            Loader {
                Layout.fillWidth: true
                active: !formCard.modelData.isUrl
                visible: active

                sourceComponent: QuestionCards {
                    answers: formCard.modelData.answers
                    isFront: false
                    onSubmitted: formCard.modelData.submit()
                    onSkipped: formCard.modelData.skip()
                }
            }

            Label {
                Layout.fillWidth: true
                visible: formCard.modelData.isUrl
                text: formCard.modelData.url === "" ? qsTr("The page’s address isn’t one Trestle opens.") : formCard.modelData.url
                textFormat: Text.PlainText
                font.family: "monospace"
                color: Theme.text
                wrapMode: Text.WrapAnywhere
            }

            RowLayout {
                Layout.fillWidth: true
                visible: formCard.modelData.isUrl
                spacing: 8

                Item {
                    Layout.fillWidth: true
                }

                Button {
                    text: qsTr("Skip")
                    onClicked: formCard.modelData.skip()
                }

                Button {
                    text: qsTr("Open in Browser")
                    highlighted: true
                    enabled: formCard.modelData.url !== ""
                    onClicked: formCard.modelData.openUrl()
                }
            }

            FailureLabel {
                text: formCard.modelData.failure
            }
        }
    }
}
