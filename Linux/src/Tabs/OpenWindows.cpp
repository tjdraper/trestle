#include "Tabs/OpenWindows.h"

#include <QJsonArray>
#include <QSet>

#include <algorithm>

namespace {

const QString windowsKey = QStringLiteral("windows");
const QString tabsKey = QStringLiteral("tabs");
const QString selectedTabKey = QStringLiteral("selectedTab");
const QString widthKey = QStringLiteral("width");
const QString heightKey = QStringLiteral("height");
const QString sessionWidthKey = QStringLiteral("sessionWidth");
const QString dashboardKey = QStringLiteral("dashboard");
const QString runnerIdKey = QStringLiteral("runnerId");
const QString sessionIdKey = QStringLiteral("sessionId");

std::optional<OpenWindows::Tab> readTab(const QJsonObject& json) {
    if (json.value(dashboardKey).toBool()) {
        return OpenWindows::Tab{};
    }
    const SessionReference session{.runnerId = json.value(runnerIdKey).toString(), .sessionId = json.value(sessionIdKey).toString()};
    if (session.runnerId.isEmpty() || session.sessionId.isEmpty()) {
        return std::nullopt;
    }
    return OpenWindows::Tab{session};
}

} // namespace

QJsonObject OpenWindows::toJson() const {
    QJsonArray windowsJson;
    for (const Window& window : windows) {
        QJsonArray tabsJson;
        for (const Tab& tab : window.tabs) {
            tabsJson.append(tab.session ? QJsonObject{{runnerIdKey, tab.session->runnerId}, {sessionIdKey, tab.session->sessionId}}
                                        : QJsonObject{{dashboardKey, true}});
        }
        QJsonObject windowJson{{tabsKey, tabsJson}, {selectedTabKey, window.selectedTab}};
        if (window.size.isValid()) {
            windowJson.insert(widthKey, window.size.width());
            windowJson.insert(heightKey, window.size.height());
        }
        if (!window.sessionWidth.isEmpty()) {
            windowJson.insert(sessionWidthKey, window.sessionWidth);
        }
        windowsJson.append(windowJson);
    }
    return {{windowsKey, windowsJson}};
}

OpenWindows OpenWindows::fromJson(const QJsonObject& json) {
    OpenWindows read;
    QSet<QString> seen;
    for (const auto& windowValue : json.value(windowsKey).toArray()) {
        const QJsonObject windowJson = windowValue.toObject();
        const qsizetype selected = windowJson.value(selectedTabKey).toInteger();
        Window window;
        qsizetype place = 0;
        for (const auto& tabValue : windowJson.value(tabsKey).toArray()) {
            const std::optional<Tab> tab = readTab(tabValue.toObject());
            const QString key = tab && tab->session ? tab->session->key() : dashboardKey;
            if (tab && !seen.contains(key)) {
                seen.insert(key);
                // When the selected tab is left out, the one after it takes its place.
                window.selectedTab += place < selected ? 1 : 0;
                window.tabs.append(*tab);
            }
            ++place;
        }
        if (window.tabs.isEmpty()) {
            continue;
        }
        window.selectedTab = std::min(window.selectedTab, window.tabs.size() - 1);
        const QSize size(windowJson.value(widthKey).toInt(), windowJson.value(heightKey).toInt());
        if (!size.isEmpty()) {
            window.size = size;
        }
        window.sessionWidth = windowJson.value(sessionWidthKey).toString();
        read.windows.append(window);
    }
    return read;
}
