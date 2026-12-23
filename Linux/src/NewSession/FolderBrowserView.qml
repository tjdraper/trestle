pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// Chooses a folder on a runner's computer, in place of the project list it opens from, which Projects goes
// back to. The arrows highlight a row while the path keeps the keyboard, and Return goes into the
// highlighted one, or chooses the path when none is.
ColumnLayout {
    id: view

    required property RunnerLink link
    required property string startingAt
    // The folder above first, when there is one.
    readonly property var rows: (browser.hasParent ? [".."] : []).concat(browser.names)
    property int highlighted: -1

    signal chosen(folder: string)
    signal cancelled

    function use(index: int) {
        if (browser.hasParent && index === 0) {
            browser.goUp();
        } else {
            browser.goInto(rows[index]);
        }
        path.forceActiveFocus();
    }

    function move(step: int) {
        if (rows.length === 0) {
            return;
        }
        const first = step > 0 ? 0 : rows.length - 1;
        highlighted = highlighted < 0 ? first : Math.max(0, Math.min(rows.length - 1, highlighted + step));
        list.positionViewAtIndex(highlighted, ListView.Contain);
    }

    spacing: 0

    FolderBrowser {
        id: browser

        link: view.link
        onChosen: folder => view.chosen(folder)
        onPathChanged: view.highlighted = -1
    }

    Component.onCompleted: {
        browser.start(startingAt);
        path.forceActiveFocus();
    }

    RowLayout {
        Layout.fillWidth: true
        Layout.preferredHeight: 34
        Layout.leftMargin: 10
        Layout.rightMargin: 6
        spacing: 6

        SymbolIcon {
            name: "folder"
        }

        TextField {
            id: path

            Layout.fillWidth: true
            leftPadding: 0
            rightPadding: 0
            placeholderText: "~/projects/website"
            placeholderTextColor: Theme.tertiaryText
            color: Theme.text
            selectionColor: Theme.selection
            selectedTextColor: Theme.text
            font.family: "monospace"
            background: null
            Accessible.name: qsTr("Path")
            text: browser.path
            onTextEdited: browser.path = text
            onAccepted: view.highlighted >= 0 ? view.use(view.highlighted) : browser.choose()
            Keys.onUpPressed: view.move(-1)
            Keys.onDownPressed: view.move(1)
            Keys.onEscapePressed: view.cancelled()
        }
    }

    Rectangle {
        Layout.fillWidth: true
        implicitHeight: 1
        color: Theme.separator
    }

    ListView {
        id: list

        Layout.fillWidth: true
        Layout.fillHeight: true
        Layout.leftMargin: 6
        Layout.rightMargin: 6
        clip: true
        topMargin: 6
        bottomMargin: 6
        spacing: 2
        boundsBehavior: Flickable.StopAtBounds
        model: view.rows
        ScrollBar.vertical: ScrollBar {}

        delegate: ChoiceRow {
            required property int index
            required property string modelData

            width: ListView.view.width
            title: modelData
            symbol: browser.hasParent && index === 0 ? "up" : "folder"
            isHighlighted: index === view.highlighted
            onUsed: view.use(index)
        }

        Label {
            anchors.centerIn: parent
            width: parent.width - 20
            horizontalAlignment: Text.AlignHCenter
            visible: text !== ""
            text: browser.listingFailure !== "" ? browser.listingFailure : browser.path === "" || browser.names.length > 0 ? "" : browser.path.endsWith("/") ? qsTr("No Folders Inside") : qsTr("No Matching Folders")
            textFormat: Text.PlainText
            color: Theme.secondaryText
            wrapMode: Text.Wrap
        }
    }

    Rectangle {
        Layout.fillWidth: true
        implicitHeight: 1
        color: Theme.separator
    }

    FailureLabel {
        Layout.topMargin: 6
        Layout.leftMargin: 10
        Layout.rightMargin: 10
        text: browser.choosingFailure
    }

    RowLayout {
        Layout.fillWidth: true
        Layout.margins: 6
        spacing: 8

        Button {
            Layout.preferredHeight: 26
            text: qsTr("Projects")
            onClicked: view.cancelled()

            ToolTip.text: qsTr("Go back to the runner’s projects")
            ToolTip.visible: hovered
            ToolTip.delay: 600
        }

        Item {
            Layout.fillWidth: true
        }

        Button {
            Layout.preferredHeight: 26
            text: qsTr("Choose")
            enabled: !browser.isChoosing && browser.path !== ""
            onClicked: browser.choose()
        }
    }
}
