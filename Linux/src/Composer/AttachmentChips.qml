pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// The attachments waiting in the box, one chip each, above the text: a thumbnail for an image, and its
// name with its size, its upload's progress, or why the runner refused it. Choosing one opens it.
Flow {
    id: chips

    required property Composer composer

    spacing: 6

    Repeater {
        model: chips.composer.attachments

        delegate: AbstractButton {
            id: chip

            required property PromptAttachment modelData
            readonly property bool failed: modelData.failure !== ""

            width: Math.min(implicitWidth, chips.width)
            padding: 5
            text: modelData.name
            Accessible.name: qsTr("Open %1").arg(modelData.name)
            ToolTip.text: failed ? modelData.failure : modelData.name
            ToolTip.visible: hovered
            ToolTip.delay: 600
            onClicked: chips.composer.open(modelData)

            background: Rectangle {
                color: Theme.fill
                border.color: chip.failed ? Theme.red : Theme.separator
                radius: Math.min(8, Theme.radius)
            }

            contentItem: RowLayout {
                spacing: 8

                Item {
                    Layout.preferredWidth: 32
                    Layout.preferredHeight: 32

                    Image {
                        id: thumbnail

                        anchors.fill: parent
                        source: chip.modelData.thumbnail
                        sourceSize: Qt.size(64, 64)
                        fillMode: Image.PreserveAspectCrop
                        asynchronous: true
                        clip: true
                    }

                    SymbolIcon {
                        anchors.centerIn: parent
                        width: 22
                        height: 22
                        visible: thumbnail.status !== Image.Ready
                        name: "file"
                    }
                }

                ColumnLayout {
                    Layout.maximumWidth: chip.failed ? 320 : 180
                    spacing: 1

                    Label {
                        Layout.fillWidth: true
                        text: chip.modelData.name
                        textFormat: Text.PlainText
                        color: Theme.text
                        elide: Text.ElideMiddle
                    }

                    ProgressBar {
                        Layout.fillWidth: true
                        visible: chip.modelData.isUploading
                        value: chip.modelData.progress
                    }

                    Label {
                        Layout.fillWidth: true
                        visible: !chip.modelData.isUploading
                        text: chip.failed ? chip.modelData.failure : chip.modelData.size
                        textFormat: Text.PlainText
                        color: chip.failed ? Theme.red : Theme.secondaryText
                        font.pointSize: Application.font.pointSize * 0.85
                        wrapMode: Text.Wrap
                        maximumLineCount: 2
                        elide: Text.ElideRight
                    }
                }

                SymbolButton {
                    Layout.preferredWidth: 22
                    Layout.preferredHeight: 22
                    text: qsTr("Remove %1").arg(chip.modelData.name)
                    symbol: "cross"
                    enabled: !chip.modelData.isUploading
                    onClicked: chips.composer.remove(chip.modelData)
                }
            }
        }
    }
}
