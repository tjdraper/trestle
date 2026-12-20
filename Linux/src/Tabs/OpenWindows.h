#pragma once

#include "Session/SessionReference.h"

#include <QJsonObject>
#include <QList>
#include <QSize>
#include <QString>

#include <optional>

// The windows open when the app was last seen, with their tabs, to bring back at the next launch.
// macOS keeps this for the Mac app; Linux has no such thing. It names sessions by their runner and ID
// only, so nothing said in one is written down. Wayland doesn't let an app say where its windows go,
// so only their size is kept.
struct OpenWindows {
    struct Tab {
        // None for the dashboard.
        std::optional<SessionReference> session;

        bool operator==(const Tab&) const = default;
    };

    struct Window {
        QList<Tab> tabs;
        qsizetype selectedTab = 0;
        QSize size = {};
        // How wide its sessions' conversations run, or empty for the default.
        QString sessionWidth = {};

        bool operator==(const Window&) const = default;
    };

    // The one in front last, so it's the last brought back and ends up in front again.
    QList<Window> windows;

    [[nodiscard]] QJsonObject toJson() const;
    // A tab that can't be read, or that an earlier one already shows, is left out, and a window left
    // with none with it, so one bad entry doesn't lose the rest.
    [[nodiscard]] static OpenWindows fromJson(const QJsonObject& json);

    bool operator==(const OpenWindows&) const = default;
};
