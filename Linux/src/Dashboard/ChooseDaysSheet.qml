import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// The first and last day the dashboard shows.
Sheet {
    id: sheet

    required property DashboardFilters filters

    width: 340

    contentItem: ColumnLayout {
        spacing: 12

        Label {
            text: qsTr("Choose Days")
            color: Theme.text
            font.bold: true
        }

        GridLayout {
            Layout.fillWidth: true
            columns: 2
            columnSpacing: 12
            rowSpacing: 8

            Label {
                text: qsTr("From")
                color: Theme.text
            }

            DateField {
                id: from

                Layout.fillWidth: true
            }

            Label {
                text: qsTr("Through")
                color: Theme.text
            }

            DateField {
                id: through

                Layout.fillWidth: true
                date: new Date()
            }
        }

        RowLayout {
            Layout.alignment: Qt.AlignRight
            spacing: 8

            Button {
                text: qsTr("Cancel")
                onClicked: sheet.close()
            }

            Button {
                text: qsTr("Show")
                highlighted: true
                onClicked: {
                    sheet.filters.chooseDays(from.date, through.date);
                    sheet.close();
                }
            }
        }
    }
}
