import QtQuick
import QtQuick.Controls

import Trestle

// What to do with a path in the transcript. Nothing is read from the runner until a person picks an
// item.
FittedMenu {
    id: fileMenu

    required property SessionFiles files
    property string path

    CommandItem {
        text: fileMenu.path.substring(fileMenu.path.lastIndexOf("/") + 1)
        enabled: false
    }

    MenuSeparator {}

    CommandItem {
        text: qsTr("Quick Look")
        isOffered: fileMenu.files?.isImage(fileMenu.path) ?? false
        onTriggered: fileMenu.files.quickLook(fileMenu.path)
    }

    CommandItem {
        text: qsTr("Open")
        onTriggered: fileMenu.files.open(fileMenu.path)
    }

    CommandItem {
        text: qsTr("Save As…")
        onTriggered: fileMenu.files.saveAs(fileMenu.path, fileMenu.parent.Window.window)
    }

    CommandItem {
        text: qsTr("Show in File Manager")
        isOffered: fileMenu.files?.isOnThisComputer() ?? false
        onTriggered: fileMenu.files.showInFiles(fileMenu.path)
    }

    MenuSeparator {}

    CommandItem {
        text: qsTr("Copy Path")
        onTriggered: fileMenu.files.copyPath(fileMenu.path)
    }
}
