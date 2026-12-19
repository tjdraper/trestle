pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// Chooses a folder on a runner's computer. The arrows highlight a row while the path keeps the
// keyboard, and Return goes into the highlighted one, or chooses the path when none is.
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
        const first = step > 0 ? 0 : rows.length - 1;
        highlighted = highlighted < 0 ? first : Math.max(0, Math.min(rows.length - 1, highlighted + step));
        list.positionViewAtIndex(highlighted, ListView.Contain);
    }

    spacing: 8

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

    TextField {
        id: path

        Layout.fillWidth: true
        placeholderText: "~/projects/website"
        placeholderTextColor: Theme.tertiaryText
        color: Theme.text
        font.family: "monospace"
        Accessible.name: qsTr("Path")
        text: browser.path
        onTextEdited: browser.path = text
        onAccepted: view.highlighted >= 0 ? view.use(view.highlighted) : browser.choose()
        Keys.onUpPressed: view.move(-1)
        Keys.onDownPressed: view.move(1)
        Keys.onEscapePressed: view.cancelled()
    }

    FailureLabel {
        text: browser.choosingFailure
    }

    Rectangle {
        Layout.fillWidth: true
        Layout.preferredHeight: 200
        color: Theme.content
        border.color: Theme.separator
        radius: Math.min(6, Theme.radius)

        ListView {
            id: list

            anchors.fill: parent
            anchors.margins: 1
            clip: true
            boundsBehavior: Flickable.StopAtBounds
            model: view.rows
            ScrollBar.vertical: ScrollBar {}

            delegate: Rectangle {
                id: row

                required property int index
                required property string modelData
                readonly property bool isHighlighted: index === view.highlighted

                width: list.width
                height: 28
                color: isHighlighted ? Theme.accent : "transparent"
                Accessible.role: Accessible.ListItem
                Accessible.name: modelData
                Accessible.onPressAction: view.use(index)

                RowLayout {
                    anchors.fill: parent
                    anchors.leftMargin: 10
                    anchors.rightMargin: 10
                    spacing: 8

                    SymbolIcon {
                        name: browser.hasParent && row.index === 0 ? "up" : "folder"
                        tint: row.isHighlighted ? Theme.accentText : Theme.accent
                    }

                    Label {
                        Layout.fillWidth: true
                        text: row.modelData
                        textFormat: Text.PlainText
                        color: row.isHighlighted ? Theme.accentText : Theme.text
                        elide: Text.ElideRight
                    }
                }

                TapHandler {
                    onTapped: view.use(row.index)
                }
            }
        }

        Label {
            anchors.centerIn: parent
            width: parent.width - 40
            horizontalAlignment: Text.AlignHCenter
            visible: text !== ""
            text: browser.listingFailure !== "" ? browser.listingFailure : browser.names.length > 0 ? "" : qsTr("No Matching Folders")
            textFormat: Text.PlainText
            color: Theme.secondaryText
            wrapMode: Text.Wrap
        }
    }

    RowLayout {
        Layout.alignment: Qt.AlignRight
        spacing: 8

        Button {
            text: qsTr("Cancel")
            onClicked: view.cancelled()
        }

        Button {
            text: qsTr("Choose")
            enabled: !browser.isChoosing && browser.path !== ""
            onClicked: browser.choose()
        }
    }
}
