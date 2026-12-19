#pragma once

#include <QString>

// Where the sidebar points the list.
struct SidebarPlace {
    enum class Kind : quint8 {
        All,
        NeedsYou,
        Pinned,
        Archived,
        // A project in Favorites, which shows the same sessions as the project under its runner,
        // without both rows showing as chosen.
        Favorite,
        Runner,
        Project,
    };

    Kind kind = Kind::All;
    QString runnerId = {};
    QString projectId = {};

    [[nodiscard]] bool isProject() const { return kind == Kind::Favorite || kind == Kind::Project; }
    // Its row in the sidebar.
    [[nodiscard]] QString key() const { return QString::number(static_cast<int>(kind)) + u'|' + runnerId + u'|' + projectId; }

    bool operator==(const SidebarPlace&) const = default;
};
