import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// Relays a line's login command running on the runner, from the runner's settings.
Sheet {
    id: sheet

    required property RunnerLink link
    readonly property LineLogin login: link.login

    // The login ends when the runner's connection does, and when the runner refuses to start it.
    onLoginChanged: {
        if (login === null) {
            sheet.close();
        }
    }
    onClosed: {
        sheet.link.endLogin();
        sheet.destroy();
    }

    contentItem: ColumnLayout {
        spacing: 12

        Label {
            Layout.fillWidth: true
            text: sheet.login?.title ?? ""
            textFormat: Text.PlainText
            color: Theme.text
            font.bold: true
            wrapMode: Text.Wrap
        }

        LineLoginSteps {
            Layout.fillWidth: true
            link: sheet.link
        }
    }
}
