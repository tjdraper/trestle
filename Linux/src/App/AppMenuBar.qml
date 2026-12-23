pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls

import Trestle

// The menu bar in every window of tabs, with every action the app can take.
MenuBar {
    id: menuBar

    required property AppActions actions

    // Every command the menus offer now, in their order, for the palette. Each `id` stays the same when
    // its title changes, such as from Show Sidebar to Hide Sidebar.
    function commands(): var {
        const found = [];
        for (let i = 0; i < menus.length; ++i) {
            const menu = menus[i];
            for (let j = 0; j < menu.count; ++j) {
                const item = menu.itemAt(j) as CommandItem;
                if (item === null || item.action === null || !item.enabled || item.action === actions.openPalette) {
                    continue;
                }
                const title = menu.title.replace("&", "");
                found.push({
                    id: title + " " + j,
                    title: item.text,
                    menu: title,
                    shortcut: item.shortcutText,
                    action: item.action
                });
            }
        }
        return found;
    }

    FittedMenu {
        title: qsTr("&File")

        CommandItem {
            action: menuBar.actions.newSession
        }

        MenuSeparator {}

        CommandItem {
            action: menuBar.actions.closeTab
        }

        CommandItem {
            action: menuBar.actions.closeWindow
        }

        MenuSeparator {}

        CommandItem {
            action: menuBar.actions.settings
        }

        CommandItem {
            action: menuBar.actions.quit
        }
    }

    FittedMenu {
        title: qsTr("&View")

        CommandItem {
            action: menuBar.actions.search
        }

        CommandItem {
            action: menuBar.actions.openPalette
        }

        MenuSeparator {}

        CommandItem {
            action: menuBar.actions.toggleSidebar
        }

        MenuSeparator {}

        CommandItem {
            action: menuBar.actions.bigger
        }

        CommandItem {
            action: menuBar.actions.smaller
        }

        CommandItem {
            action: menuBar.actions.actualSize
        }

        MenuSeparator {}

        CommandItem {
            action: menuBar.actions.narrow
        }

        CommandItem {
            action: menuBar.actions.medium
        }

        CommandItem {
            action: menuBar.actions.wide
        }

        CommandItem {
            action: menuBar.actions.fullWidth
        }

        CommandItem {
            action: menuBar.actions.defaultWidth
        }

        MenuSeparator {}

        CommandItem {
            action: menuBar.actions.scrollTop
        }

        CommandItem {
            action: menuBar.actions.scrollEnd
        }

        CommandItem {
            action: menuBar.actions.pageUp
        }

        CommandItem {
            action: menuBar.actions.pageDown
        }

        MenuSeparator {}

        CommandItem {
            action: menuBar.actions.fullScreen
        }
    }

    SessionMenu {
        title: qsTr("&Session")
        actions: menuBar.actions

        MenuSeparator {}

        CommandItem {
            action: menuBar.actions.stopTurn
        }

        CommandItem {
            action: menuBar.actions.favorite
        }
    }

    FittedMenu {
        id: windowMenu

        title: qsTr("&Window")

        CommandItem {
            action: menuBar.actions.showDashboard
        }

        CommandItem {
            action: menuBar.actions.welcome
        }

        MenuSeparator {}

        CommandItem {
            action: menuBar.actions.nextTab
        }

        CommandItem {
            action: menuBar.actions.previousTab
        }

        Instantiator {
            model: 8

            delegate: CommandItem {
                id: tabItem

                required property int index

                action: Action {
                    text: qsTr("Select Tab %1").arg(tabItem.index + 1)
                    shortcut: "Ctrl+" + (tabItem.index + 1)
                    enabled: !menuBar.actions.isBlocked && tabItem.index < menuBar.actions.tabs.count
                    onTriggered: menuBar.actions.tabs.select(tabItem.index)
                }
            }

            // After the dashboard, the welcome, their separator, and the two tab commands.
            onObjectAdded: (index, object) => windowMenu.insertItem(5 + index, object as CommandItem)
        }

        CommandItem {
            action: menuBar.actions.lastTab
        }

        MenuSeparator {}

        CommandItem {
            action: menuBar.actions.moveTab
        }

        CommandItem {
            action: menuBar.actions.mergeWindows
        }
    }

    FittedMenu {
        title: qsTr("&Help")

        CommandItem {
            action: menuBar.actions.checkForUpdates
        }

        CommandItem {
            action: menuBar.actions.launcher
            isOffered: menuBar.actions.launcherEntry.canAdd || menuBar.actions.launcherEntry.isAdded
        }
    }
}
