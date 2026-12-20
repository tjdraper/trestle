pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// A form, from ACP's elicitation: its questions as cards, or for a URL form the whole URL, opened only
// when the person chooses to (spec §10).
ColumnLayout {
    id: view

    required property SessionBar bar
    // Whether its shortcuts work, which only the tab in front takes.
    required property bool isFront
    readonly property bool isUrl: bar.shows === SessionBar.UrlForm
    readonly property int count: bar.answers?.questions.length ?? 0

    spacing: 10

    RowLayout {
        Layout.fillWidth: true
        spacing: 10

        SymbolIcon {
            Layout.alignment: Qt.AlignTop
            name: "question"
            tint: Theme.orange
        }

        TwoLines {
            first: view.isUrl ? qsTr("The agent asks you to open a page") : view.count === 1 ? qsTr("The agent has a question") : qsTr("The agent has %1 questions").arg(view.count)
            second: view.bar.message
        }
    }

    Loader {
        Layout.fillWidth: true
        active: !view.isUrl && view.bar.answers !== null
        visible: active

        sourceComponent: QuestionCards {
            answers: view.bar.answers
            isFront: view.isFront
            onSubmitted: view.bar.submitForm()
            onSkipped: view.bar.skipForm()
        }
    }

    Label {
        Layout.fillWidth: true
        visible: view.isUrl
        text: view.bar.url === "" ? qsTr("The page’s address isn’t one Trestle opens.") : view.bar.url
        textFormat: Text.PlainText
        font.family: "monospace"
        color: Theme.text
        wrapMode: Text.WrapAnywhere
    }

    RowLayout {
        Layout.fillWidth: true
        visible: view.isUrl
        spacing: 8

        Item {
            Layout.fillWidth: true
        }

        Button {
            text: qsTr("Skip")
            onClicked: view.bar.skipForm()
        }

        Button {
            text: qsTr("Open in Browser")
            highlighted: true
            enabled: view.bar.url !== ""
            onClicked: view.bar.openUrl()
        }
    }

    Shortcut {
        sequence: "Escape"
        enabled: view.isFront && view.isUrl
        onActivated: view.bar.skipForm()
    }

    Shortcut {
        sequences: ["Return", "Enter"]
        enabled: view.isFront && view.isUrl && view.bar.url !== ""
        onActivated: view.bar.openUrl()
    }
}
