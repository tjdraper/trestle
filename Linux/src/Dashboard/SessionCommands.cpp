#include "Dashboard/SessionCommands.h"

#include <algorithm>
#include <utility>

SessionCommands::SessionCommands(DashboardModel& model, Copy copy, QObject* parent)
    : QObject(parent), m_model(model), m_copy(std::move(copy)) {
    connect(&m_model, &DashboardModel::selectionChanged, this, &SessionCommands::update);
    connect(&m_organizer, &SessionOrganizer::failed, this, &SessionCommands::failed);
}

void SessionCommands::update() {
    m_items = m_model.selectedItems();
    emit changed();
}

bool SessionCommands::pins() const {
    return std::ranges::any_of(m_items, [](const SessionItem& item) { return !item.summary.pinned; });
}

bool SessionCommands::marksUnread() const {
    return std::ranges::any_of(m_items, [](const SessionItem& item) { return !item.summary.unread; });
}

bool SessionCommands::archives() const {
    return std::ranges::any_of(m_items, [](const SessionItem& item) { return !item.summary.archived; });
}

void SessionCommands::open() {
    // Opening the first can change the selection.
    const QList<SessionItem> items = m_items;
    for (const SessionItem& item : items) {
        emit openRequested(m_model.reference(item));
    }
}

void SessionCommands::rename() {
    if (canRename()) {
        m_model.setRenamingKey(m_items.constFirst().key());
    }
}

void SessionCommands::endRenaming(const QString& title) {
    const QString key = m_model.renamingKey();
    m_model.setRenamingKey({});
    const auto renamed = std::ranges::find(m_items, key, &SessionItem::key);
    const QString trimmed = title.trimmed();
    if (renamed != m_items.end() && !trimmed.isEmpty() && trimmed != renamed->title()) {
        m_organizer.rename(*renamed, trimmed);
    }
}

void SessionCommands::cancelRenaming() {
    m_model.setRenamingKey({});
}

void SessionCommands::pin() {
    m_organizer.pin(m_items, pins());
}

void SessionCommands::markRead() {
    m_organizer.markRead(m_items, !marksUnread());
}

void SessionCommands::archive() {
    m_organizer.archive(m_items, archives());
}

QString SessionCommands::resumeCommands() const {
    QStringList commands;
    for (const SessionItem& item : m_items) {
        commands.append(item.resumeCommand());
    }
    commands.removeAll(QString());
    return commands.join(u'\n');
}

QString SessionCommands::sessionLinks() const {
    QStringList links;
    for (const SessionItem& item : m_items) {
        links.append(item.sessionLink());
    }
    links.removeAll(QString());
    return links.join(u'\n');
}

void SessionCommands::copyResume() const {
    m_copy(resumeCommands());
}

void SessionCommands::copyLinks() const {
    m_copy(sessionLinks());
}

void SessionCommands::askToDelete() {
    if (m_items.isEmpty()) {
        return;
    }
    m_deleting = m_items;
    const auto imported = std::ranges::count_if(m_deleting, [](const SessionItem& item) { return !item.summary.importedFrom.isEmpty(); });
    QString warning = tr("This deletes it in its harness too, and can’t be undone.");
    if (imported == m_deleting.size()) {
        warning = tr("This deletes the copy Trestle imported, and nothing where it came from.");
    } else if (imported > 0) {
        warning = tr("This deletes each one in its harness too, and the copies Trestle imported, and can’t be undone.");
    }
    emit deletionAsked(m_deleting.size() == 1 ? tr("Delete “%1”?").arg(m_deleting.constFirst().title())
                                              : tr("Delete %1 Sessions?").arg(m_deleting.size()),
                       warning);
}

void SessionCommands::confirmDeletion() {
    m_organizer.remove(std::exchange(m_deleting, {}));
}

RunnerLink::Ptr SessionCommands::link(const QString& runnerId) const {
    const QList<RunnerLink*> links = m_model.runners()->links();
    const auto found = std::ranges::find(links, runnerId, &RunnerLink::linkId);
    return found == links.end() ? nullptr : (*found)->shared_from_this();
}

std::optional<SessionCommands::PlacedProject> SessionCommands::project(const SidebarPlace& place) const {
    const RunnerLink::Ptr runner = place.isProject() ? link(place.runnerId) : nullptr;
    const std::optional<Project> project = runner ? runner->sessions().project(place.projectId) : std::nullopt;
    return project ? std::optional(PlacedProject{.link = runner, .project = *project}) : std::nullopt;
}

bool SessionCommands::favorites() const {
    const std::optional<PlacedProject> placed = project(m_model.sidebar()->place());
    return !placed || !placed->project.favorite;
}

void SessionCommands::favorite() {
    favorite(m_model.sidebar()->place());
}

void SessionCommands::favoriteRow(const QString& key) {
    const QList<KeyedRows::Row>& rows = m_model.sidebar()->rows()->rows();
    const int index = m_model.sidebar()->rows()->indexOf(key);
    if (index >= 0) {
        favorite(static_cast<const SidebarRow*>(rows.at(index).value.constData())->place);
    }
}

void SessionCommands::favorite(const SidebarPlace& place) {
    if (const std::optional<PlacedProject> placed = project(place)) {
        m_organizer.favorite(*placed->link, placed->project.projectId, !placed->project.favorite);
    }
}

void SessionCommands::moveFavorite(const QString& key, int destination) {
    const DashboardSidebar& sidebar = *m_model.sidebar();
    const QStringList order = sidebar.favoritesMoving(key, destination);
    if (order.isEmpty()) {
        return;
    }
    const auto* row = static_cast<const SidebarRow*>(m_model.sidebar()->rows()->rows().at(destination).value.constData());
    if (const RunnerLink::Ptr runner = link(row->place.runnerId)) {
        m_organizer.orderFavorites(*runner, order);
    }
}
