pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

import Trestle

// A day, a month ago to begin with, chosen from a calendar that drops down.
Button {
    id: field

    property date date: {
        const now = new Date();
        return new Date(now.getFullYear(), now.getMonth(), now.getDate() - 30);
    }

    text: field.date.toLocaleDateString(Qt.locale(), Locale.ShortFormat)
    onClicked: {
        if (calendar.visible) {
            calendar.close();
            return;
        }
        grid.month = field.date.getMonth();
        grid.year = field.date.getFullYear();
        calendar.open();
    }

    Popup {
        id: calendar

        function turn(months: int) {
            const first = new Date(grid.year, grid.month + months, 1);
            grid.year = first.getFullYear();
            grid.month = first.getMonth();
        }

        y: field.height + 4
        x: field.width - width
        // A press on the button leaves it open for the click to close.
        closePolicy: Popup.CloseOnEscape | Popup.CloseOnPressOutsideParent
        padding: 10
        palette.active.windowText: Theme.text
        palette.inactive.windowText: Theme.text
        palette.disabled.windowText: Theme.tertiaryText
        palette.active.text: Theme.text
        palette.inactive.text: Theme.text
        palette.disabled.text: Theme.tertiaryText
        palette.button: Theme.fill
        palette.active.buttonText: Theme.text
        palette.inactive.buttonText: Theme.text
        palette.disabled.buttonText: Theme.tertiaryText

        background: Rectangle {
            color: Theme.content
            border.color: Theme.separator
            radius: Math.min(6, Theme.radius)
        }

        contentItem: ColumnLayout {
            spacing: 6

            RowLayout {
                Layout.fillWidth: true

                Button {
                    flat: true
                    text: "‹"
                    Accessible.name: qsTr("Previous month")
                    onClicked: calendar.turn(-1)
                }

                Label {
                    Layout.fillWidth: true
                    horizontalAlignment: Text.AlignHCenter
                    text: grid.title
                    color: Theme.text
                }

                Button {
                    flat: true
                    text: "›"
                    Accessible.name: qsTr("Next month")
                    onClicked: calendar.turn(1)
                }
            }

            DayOfWeekRow {
                Layout.fillWidth: true
                delegate: Label {
                    required property string shortName

                    text: shortName
                    color: Theme.tertiaryText
                    horizontalAlignment: Text.AlignHCenter
                }
            }

            MonthGrid {
                id: grid

                Layout.fillWidth: true

                delegate: Button {
                    id: dayButton

                    required property int day
                    required property int month
                    required property int year

                    implicitWidth: 34
                    implicitHeight: 28
                    flat: !highlighted
                    highlighted: day === field.date.getDate() && month === field.date.getMonth() && year === field.date.getFullYear()
                    opacity: month === grid.month ? 1 : 0.4
                    text: day
                    onClicked: {
                        field.date = new Date(dayButton.year, dayButton.month, dayButton.day);
                        calendar.close();
                    }
                }
            }
        }
    }
}
