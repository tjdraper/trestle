#include "Dashboard/DashboardSidebar.h"

#include "Session/SessionItem.h"

#include <algorithm>

namespace {

using Kind = SidebarPlace::Kind;

SidebarRow placeRow(const QString& title, const char* symbol, const SidebarPlace& place, int count = 0) {
    return {.kind = SidebarRow::Kind::Place, .title = title, .symbol = QString::fromLatin1(symbol), .count = count, .place = place};
}

// How many of each project's sessions aren't archived.
QHash<QString, int> countsByProject(const RunnerSessions& sessions) {
    QHash<QString, int> counts;
    for (const SessionSummary& summary : sessions.byId()) {
        if (!summary.archived) {
            ++counts[summary.projectId];
        }
    }
    return counts;
}

SidebarRow projectRow(const Project& project, const SidebarPlace& place, int count) {
    SidebarRow row = placeRow(project.name, "folder", place, count);
    row.help = project.path;
    row.isFavorite = project.favorite;
    return row;
}

class RowList {
public:
    void heading(const QString& title, const QString& key) {
        append(u"heading|" + key, {.kind = SidebarRow::Kind::Heading, .title = title});
    }
    void caption(const QString& title, const QString& key) {
        append(u"caption|" + key, {.kind = SidebarRow::Kind::Caption, .title = title});
    }
    void place(const SidebarRow& row) { append(row.place.key(), row); }
    [[nodiscard]] const QList<KeyedRows::Row>& rows() const { return m_rows; }

private:
    void append(const QString& key, const SidebarRow& row) {
        m_rows.append({.key = key, .section = {}, .value = QVariant::fromValue(row)});
    }

    QList<KeyedRows::Row> m_rows;
};

} // namespace

DashboardSidebar::DashboardSidebar(QObject* parent) : QObject(parent) {}

void DashboardSidebar::refresh(const QList<RunnerLink*>& links) {
    RowList list;
    int needsYou = 0;
    bool hasFavorites = false;
    for (RunnerLink* link : links) {
        for (const SessionSummary& summary : link->sessions().byId()) {
            needsYou += !summary.archived && SessionStatus(summary).needsYou() ? 1 : 0;
        }
        const QList<Project> favorites = link->sessions().favorites();
        if (favorites.isEmpty()) {
            continue;
        }
        if (!std::exchange(hasFavorites, true)) {
            list.heading(tr("Favorites"), QStringLiteral("favorites"));
        }
        if (links.size() > 1) {
            list.caption(link->name(), link->linkId());
        }
        const QHash<QString, int> counts = countsByProject(link->sessions());
        for (const Project& project : favorites) {
            const SidebarPlace place{.kind = Kind::Favorite, .runnerId = link->linkId(), .projectId = project.projectId};
            list.place(projectRow(project, place, counts.value(project.projectId)));
        }
    }
    list.heading(tr("Sessions"), QStringLiteral("sessions"));
    list.place(placeRow(tr("All Sessions"), "tray", {.kind = Kind::All}));
    list.place(placeRow(tr("Needs You"), "bell", {.kind = Kind::NeedsYou}, needsYou));
    list.place(placeRow(tr("Pinned"), "pin", {.kind = Kind::Pinned}));
    list.place(placeRow(tr("Archived"), "archive", {.kind = Kind::Archived}));
    list.heading(tr("Runners"), QStringLiteral("runners"));
    for (RunnerLink* link : links) {
        SidebarRow runner =
            placeRow(link->name(), link->isLocal() ? "computer" : "server", {.kind = Kind::Runner, .runnerId = link->linkId()});
        runner.isExpanded = !m_collapsed.contains(link->linkId());
        runner.link = link;
        list.place(runner);
        if (!runner.isExpanded) {
            continue;
        }
        const QHash<QString, int> counts = countsByProject(link->sessions());
        QList<Project> projects = link->sessions().projects();
        // A project whose sessions are all archived stays out of the way, as the archive keeps them.
        projects.removeIf([&](const Project& project) {
            const bool isChosen = m_place.isProject() && m_place.runnerId == link->linkId() && m_place.projectId == project.projectId;
            return !project.favorite && !isChosen && counts.value(project.projectId) == 0;
        });
        std::ranges::stable_sort(projects, [](const Project& left, const Project& right) { return left.updatedAt > right.updatedAt; });
        for (const Project& project : std::as_const(projects)) {
            const SidebarPlace place{.kind = Kind::Project, .runnerId = link->linkId(), .projectId = project.projectId};
            list.place(projectRow(project, place, counts.value(project.projectId)));
        }
    }
    m_rows.update(list.rows());
}

const SidebarRow* DashboardSidebar::rowAt(int index) const {
    if (index < 0 || index >= m_rows.count()) {
        return nullptr;
    }
    return static_cast<const SidebarRow*>(m_rows.rows().at(index).value.constData());
}

void DashboardSidebar::setPlace(const SidebarPlace& place) {
    if (place != m_place) {
        m_place = place;
        emit placeChanged();
    }
}

void DashboardSidebar::choose(const QString& key) {
    if (const SidebarRow* row = rowAt(m_rows.indexOf(key)); row != nullptr && row->isPlace()) {
        setPlace(row->place);
    }
}

void DashboardSidebar::move(int step) {
    for (int index = m_rows.indexOf(m_place.key()) + step; const SidebarRow* row = rowAt(index); index += step) {
        if (row->isPlace()) {
            setPlace(row->place);
            return;
        }
    }
}

void DashboardSidebar::toggleRunner(const QString& runnerId) {
    setRunnerExpanded(runnerId, m_collapsed.contains(runnerId));
}

void DashboardSidebar::setRunnerExpanded(const QString& runnerId, bool expanded) {
    const bool changes = m_collapsed.contains(runnerId) == expanded;
    if (!changes) {
        return;
    }
    if (expanded) {
        m_collapsed.remove(runnerId);
    } else {
        m_collapsed.insert(runnerId);
    }
    emit expansionChanged();
}

QStringList DashboardSidebar::favoritesMoving(const QString& key, int destination) const {
    const SidebarRow* moved = rowAt(m_rows.indexOf(key));
    const SidebarRow* target = rowAt(destination);
    if (moved == nullptr || target == nullptr || moved == target || !moved->isFavoriteEntry() || !target->isFavoriteEntry() ||
        moved->place.runnerId != target->place.runnerId) {
        return {};
    }
    QStringList order;
    for (int index = 0; index < m_rows.count(); ++index) {
        if (const SidebarRow* row = rowAt(index); row->isFavoriteEntry() && row->place.runnerId == moved->place.runnerId) {
            order.append(row->place.projectId);
        }
    }
    order.move(order.indexOf(moved->place.projectId), order.indexOf(target->place.projectId));
    return order;
}

QString DashboardSidebar::title(const SidebarPlace& place, const QList<RunnerLink*>& links) {
    switch (place.kind) {
    case Kind::All:
        return tr("All Sessions");
    case Kind::NeedsYou:
        return tr("Needs You");
    case Kind::Pinned:
        return tr("Pinned");
    case Kind::Archived:
        return tr("Archived");
    case Kind::Favorite:
    case Kind::Runner:
    case Kind::Project:
        break;
    }
    const auto link = std::ranges::find(links, place.runnerId, &RunnerLink::linkId);
    if (link == links.end()) {
        return tr("Runner");
    }
    if (!place.isProject()) {
        return (*link)->name();
    }
    const std::optional<Project> project = (*link)->sessions().project(place.projectId);
    return project ? project->name : tr("Project");
}
