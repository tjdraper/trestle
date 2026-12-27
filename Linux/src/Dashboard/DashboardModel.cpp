#include "Dashboard/DashboardModel.h"

#include "Dashboard/SessionRow.h"

#include <algorithm>

namespace {

using Kind = SidebarPlace::Kind;

const QString sidebarShownKey = QStringLiteral("Dashboard/SidebarShown");
const QString sidebarWidthKey = QStringLiteral("Dashboard/SidebarWidth");
constexpr int defaultSidebarWidth = 240;
constexpr int narrowestSidebar = 180;
constexpr int widestSidebar = 400;

} // namespace

DashboardModel::DashboardModel(RunnersStore& runners, QSettings& settings, QObject* parent)
    : QObject(parent), m_runners(runners), m_settings(settings) {
    m_refresh.setSingleShot(true);
    m_refresh.setInterval(0);
    connect(&m_refresh, &QTimer::timeout, this, &DashboardModel::refresh);
    connect(&m_runners, &RunnersStore::linksChanged, this, [this] {
        followRunners();
        searchAgain();
        refreshSoon();
    });
    connect(&m_sidebar, &DashboardSidebar::placeChanged, this, &DashboardModel::narrowed);
    connect(&m_sidebar, &DashboardSidebar::expansionChanged, this, [this] { m_sidebar.refresh(m_runners.links()); });
    connect(&m_filters, &DashboardFilters::changed, this, &DashboardModel::narrowed);
    connect(&m_search, &DashboardSearch::changed, this, [this] { list(false); });
    followRunners();
    refresh();
}

void DashboardModel::followRunners() {
    for (RunnerLink* link : m_runners.links()) {
        connect(&link->sessions(), &RunnerSessions::changed, this, &DashboardModel::refreshSoon, Qt::UniqueConnection);
        connect(link, &RunnerLink::statusChanged, this, &DashboardModel::refreshSoon, Qt::UniqueConnection);
    }
}

void DashboardModel::refreshSoon() {
    m_refresh.start();
}

void DashboardModel::refresh() {
    m_sidebar.refresh(m_runners.links());
    list(false);
}

void DashboardModel::narrowed() {
    m_sidebar.refresh(m_runners.links());
    searchAgain();
    list(true);
}

void DashboardModel::setQuery(const QString& query) {
    if (query == m_query) {
        return;
    }
    const bool wasSearching = isSearching();
    m_query = query;
    emit queryChanged();
    searchAgain();
    if (wasSearching != isSearching()) {
        list(true);
    }
}

void DashboardModel::searchAgain() {
    QList<DashboardSearch::Target> targets;
    if (isSearching()) {
        for (RunnerLink* link : m_runners.links()) {
            if (const std::optional<SessionFilter> filter = searchFilter(*link)) {
                targets.append({.link = link->shared_from_this(), .filter = *filter});
            }
        }
    }
    m_search.run(m_query, targets);
}

std::optional<SessionFilter> DashboardModel::searchFilter(const RunnerLink& link) const {
    const SidebarPlace& place = m_sidebar.place();
    if (!place.runnerId.isEmpty() && place.runnerId != link.linkId()) {
        return std::nullopt;
    }
    SessionFilter filter{.projectId = place.projectId, .lineId = m_filters.lineId(), .since = {}, .until = {}};
    if (const std::optional<DayRange::Interval> days = m_filters.interval()) {
        filter.since = days->since;
        filter.until = days->until;
    }
    return filter;
}

bool DashboardModel::isInPlace(const SessionItem& item) const {
    const SidebarPlace& place = m_sidebar.place();
    switch (place.kind) {
    case Kind::All:
        return true;
    case Kind::NeedsYou:
        return item.needsYou();
    case Kind::Pinned:
        return item.summary.pinned;
    case Kind::Archived:
        return item.summary.archived;
    case Kind::Runner:
        return item.link->linkId() == place.runnerId;
    case Kind::Favorite:
    case Kind::Project:
        return item.link->linkId() == place.runnerId && item.summary.projectId == place.projectId;
    }
    return true;
}

void DashboardModel::findImportedSources() {
    QMap<QString, QString> names;
    for (RunnerLink* link : m_runners.links()) {
        for (const SessionSummary& summary : link->sessions().byId()) {
            if (!summary.importedFrom.isEmpty()) {
                names.insert(summary.lineId, tr("%1 (Imported)").arg(summary.importedFrom));
            }
        }
    }
    QVariantList sources;
    for (const auto& [lineId, name] : names.asKeyValueRange()) {
        sources.append(QVariantMap{{QStringLiteral("lineId"), lineId}, {QStringLiteral("name"), name}});
    }
    if (sources != m_importedSources) {
        m_importedSources = sources;
        emit importedSourcesChanged();
    }
}

void DashboardModel::list(bool startsOver) {
    findImportedSources();
    m_items.clear();
    m_matches.clear();
    const QList<KeyedRows::Row> rows = isSearching() ? searchRows() : sessionRows();
    if (startsOver) {
        m_sessions.replace(rows);
    } else {
        m_sessions.update(rows);
    }
    m_selection.keepOnly(m_sessions.keys());
    if (!m_renamingKey.isEmpty() && !m_items.contains(m_renamingKey)) {
        setRenamingKey({});
    }
    emit listed();
    emit selectionChanged();
}

// What needs you and what's pinned first, then by day. Archived sessions show only in Archived, and
// in search.
QList<KeyedRows::Row> DashboardModel::sessionRows() {
    const QDate today = QDate::currentDate();
    const Kind place = m_sidebar.place().kind;
    QList<KeyedRows::Row> needsYou;
    QList<KeyedRows::Row> pinned;
    QList<KeyedRows::Row> byDay;
    for (const SessionItem& item : SessionItem::all(m_runners.links())) {
        if (item.summary.archived != (place == Kind::Archived) || !isInPlace(item) || !m_filters.passes(item)) {
            continue;
        }
        KeyedRows::Row row{.key = item.key(), .section = {}, .value = QVariant::fromValue(SessionRow(item, today))};
        m_items.insert(row.key, item);
        if (item.summary.pinned && place != Kind::Pinned) {
            row.section = tr("Pinned");
            pinned.append(row);
        } else if (place == Kind::All && item.needsYou()) {
            row.section = tr("Needs You");
            needsYou.append(row);
        } else {
            row.section = DayRange::heading(item.summary.updatedAt, today);
            byDay.append(row);
        }
    }
    return needsYou + pinned + byDay;
}

// The matches from every runner, best first, with the session as its runner's list has it now, which
// is newer than the hit's.
QList<KeyedRows::Row> DashboardModel::searchRows() {
    const QDate today = QDate::currentDate();
    QList<KeyedRows::Row> rows;
    for (const DashboardSearch::Result& result : m_search.results()) {
        const SessionItem item{.link = result.link,
                               .summary = result.link->sessions().session(result.hit.session.sessionId).value_or(result.hit.session)};
        if (!isInPlace(item) || !m_filters.passes(item)) {
            continue;
        }
        rows.append({.key = item.key(), .section = {}, .value = QVariant::fromValue(SessionRow(item, today, result.hit.snippet))});
        m_items.insert(item.key(), item);
        m_matches.insert(item.key(), result.hit.messageId);
    }
    QStringList heading{rows.size() == 1 ? tr("1 session") : tr("%1 sessions").arg(rows.size())};
    if (m_search.isSearching()) {
        heading.append(tr("Searching…"));
    }
    if (m_search.isIndexing()) {
        heading.append(tr("Still indexing, so recent changes may be missing."));
    }
    if (!m_search.failedRunners().isEmpty()) {
        heading.append(tr("%1 didn’t answer.").arg(QLocale().createSeparatedList(m_search.failedRunners())));
    }
    for (KeyedRows::Row& row : rows) {
        row.section = heading.join(u' ');
    }
    return rows;
}

QString DashboardModel::emptyTitle() const {
    if (m_sessions.count() > 0) {
        return {};
    }
    if (isSearching()) {
        if (m_search.isSearching()) {
            return tr("Searching…");
        }
        // With no rows there's no heading to say it.
        return m_search.failedRunners().isEmpty() ? tr("No Results for “%1”").arg(m_query.trimmed())
                                                  : tr("%1 didn’t answer.").arg(QLocale().createSeparatedList(m_search.failedRunners()));
    }
    if (m_filters.isFiltering()) {
        return tr("No Matching Sessions");
    }
    const QList<RunnerLink*> links = m_runners.links();
    const bool hasNone = std::ranges::all_of(links, [](RunnerLink* link) { return link->sessions().byId().isEmpty(); });
    const bool isConnecting = std::ranges::any_of(links, [](RunnerLink* link) { return link->status() == RunnerLink::Status::Connecting; });
    if (hasNone && isConnecting) {
        return tr("Connecting to Runners…");
    }
    switch (m_sidebar.place().kind) {
    case Kind::NeedsYou:
        return tr("Nothing Needs You");
    case Kind::Pinned:
        return tr("No Pinned Sessions");
    case Kind::Archived:
        return tr("No Archived Sessions");
    case Kind::All:
    case Kind::Favorite:
    case Kind::Runner:
    case Kind::Project:
        break;
    }
    return tr("No Sessions");
}

void DashboardModel::click(const QString& key, bool extending, bool toggling) {
    m_selection.click(m_sessions.keys(), key, extending, toggling);
    emit selectionChanged();
}

void DashboardModel::selectForMenu(const QString& key) {
    if (!m_selection.keys().contains(key)) {
        click(key, false, false);
    }
}

void DashboardModel::moveSelection(int step, bool extending) {
    m_selection.move(m_sessions.keys(), step, extending);
    emit selectionChanged();
}

void DashboardModel::selectAll() {
    m_selection.selectAll(m_sessions.keys());
    emit selectionChanged();
}

QList<SessionItem> DashboardModel::selectedItems() const {
    QList<SessionItem> items;
    const QStringList selected = m_selection.keys();
    for (const KeyedRows::Row& row : m_sessions.rows()) {
        if (selected.contains(row.key)) {
            items.append(m_items.value(row.key));
        }
    }
    return items;
}

SessionReference DashboardModel::reference(const SessionItem& item) const {
    SessionReference reference = item.reference();
    reference.messageId = m_matches.value(item.key());
    return reference;
}

void DashboardModel::setRenamingKey(const QString& key) {
    if (key != m_renamingKey) {
        m_renamingKey = key;
        emit renamingChanged();
    }
}

bool DashboardModel::isSidebarShown() const {
    return m_settings.value(sidebarShownKey, true).toBool();
}

void DashboardModel::setSidebarShown(bool shown) {
    if (shown != isSidebarShown()) {
        m_settings.setValue(sidebarShownKey, shown);
        emit sidebarShownChanged();
    }
}

int DashboardModel::sidebarWidth() const {
    return std::clamp(m_settings.value(sidebarWidthKey, defaultSidebarWidth).toInt(), narrowestSidebar, widestSidebar);
}

void DashboardModel::setSidebarWidth(int width) {
    const int before = sidebarWidth();
    m_settings.setValue(sidebarWidthKey, width);
    if (sidebarWidth() != before) {
        emit sidebarWidthChanged();
    }
}
