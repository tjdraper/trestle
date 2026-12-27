pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls

import Trestle

// The toolbar's filters: line, status, and day or range of days. Runner and project are the
// sidebar's.
SymbolButton {
    id: button

    required property DashboardModel model
    readonly property DashboardFilters filters: model.filters
    // Each line once, by ID, from every runner, then what sessions were imported from.
    readonly property var lines: {
        const found = [];
        for (const link of model.runners.links) {
            for (const line of link.lines) {
                if (!found.some(each => each.lineId === line.lineId)) {
                    found.push({
                        lineId: line.lineId,
                        name: line.name
                    });
                }
            }
        }
        return found.concat(model.importedSources);
    }

    signal daysRequested

    symbol: "filter"
    text: qsTr("Filter")
    isOn: filters.isFiltering
    onClicked: menu.toggle()

    component Choice: CommandItem {
        id: choice

        required property bool isChosen

        signal chosen

        checkable: true
        checked: isChosen
        onTriggered: {
            chosen();
            // Choosing it ended the binding.
            checked = Qt.binding(() => choice.isChosen);
        }
    }

    component StatusChoice: Choice {
        required property int status

        isChosen: button.filters.status === status
        onChosen: button.filters.status = status
    }

    component DaysChoice: Choice {
        required property int days

        isChosen: button.filters.days === days
        onChosen: button.filters.days = days
    }

    ButtonMenu {
        id: menu

        y: button.height + 4

        StatusChoice {
            text: qsTr("Any Status")
            status: DashboardFilters.AnyStatus
        }

        StatusChoice {
            text: qsTr("Needs You")
            status: DashboardFilters.NeedsYou
        }

        StatusChoice {
            text: qsTr("Working")
            status: DashboardFilters.Working
        }

        StatusChoice {
            text: qsTr("Unread")
            status: DashboardFilters.Unread
        }

        StatusChoice {
            text: qsTr("In Terminal")
            status: DashboardFilters.InTerminal
        }

        StatusChoice {
            text: qsTr("Problem")
            status: DashboardFilters.Problem
        }

        MenuSeparator {}

        DaysChoice {
            text: qsTr("Any Day")
            days: DashboardFilters.AnyDay
        }

        DaysChoice {
            text: qsTr("Today")
            days: DashboardFilters.Today
        }

        DaysChoice {
            text: qsTr("Yesterday")
            days: DashboardFilters.Yesterday
        }

        DaysChoice {
            text: qsTr("Last 7 Days")
            days: DashboardFilters.LastWeek
        }

        DaysChoice {
            text: qsTr("Last 30 Days")
            days: DashboardFilters.LastMonth
        }

        Choice {
            text: isChosen ? button.filters.daysTitle : qsTr("Choose Days…")
            isChosen: button.filters.days === DashboardFilters.ChosenDays
            onChosen: button.daysRequested()
        }

        MenuSeparator {
            visible: agents.enabled
            height: agents.enabled ? implicitHeight : 0
        }

        // Agents are a choice only once some runner has more than one.
        FittedMenu {
            id: agents

            title: qsTr("Agent")
            enabled: button.lines.length > 1

            Choice {
                text: qsTr("Any Agent")
                isChosen: button.filters.lineId === ""
                onChosen: button.filters.lineId = ""
            }

            Instantiator {
                model: button.lines

                delegate: Choice {
                    required property var modelData

                    text: modelData.name
                    isChosen: button.filters.lineId === modelData.lineId
                    onChosen: button.filters.lineId = modelData.lineId
                }

                onObjectAdded: (index, object) => agents.insertItem(index + 1, object as Choice)
                onObjectRemoved: (index, object) => agents.removeItem(object as Choice)
            }
        }

        MenuSeparator {}

        CommandItem {
            text: qsTr("Clear Filters")
            enabled: button.filters.isFiltering
            onTriggered: button.filters.clear()
        }
    }
}
