#include "CommandPalette/CommandPalette.h"

#include "Session/SessionItem.h"

#include <algorithm>
#include <utility>

CommandPalette::CommandPalette(RunnersStore& runners, SessionTabs& tabs, QString historyFile, QObject* parent)
    : QAbstractListModel(parent), m_runners(runners), m_tabs(tabs), m_historyFile(std::move(historyFile)),
      m_history(SearchPickHistory::read(m_historyFile)) {}

int CommandPalette::rowCount(const QModelIndex& parent) const {
    return parent.isValid() ? 0 : static_cast<int>(m_results.size());
}

QVariant CommandPalette::data(const QModelIndex& index, int role) const {
    if (!index.isValid() || index.row() >= m_results.size()) {
        return {};
    }
    const CommandPaletteItem& item = m_search.items().at(m_results.at(index.row()));
    switch (role) {
    case TitleRole:
        return item.title;
    case DetailRole:
        return item.detail;
    case ShortcutRole:
        return item.shortcut;
    default:
        return {};
    }
}

QHash<int, QByteArray> CommandPalette::roleNames() const {
    return {{TitleRole, "title"}, {DetailRole, "detail"}, {ShortcutRole, "shortcut"}};
}

void CommandPalette::begin(const QVariantList& commands) {
    QList<CommandPaletteItem> items;
    m_tabKeys.clear();
    m_sessions.clear();
    const QList<SessionTab*> tabs = m_tabs.tabs();
    for (const SessionTab* tab : tabs) {
        m_tabKeys.append(tab->key());
        items.append({.id = tab->key(), .title = tab->title(), .detail = tr("Tab"), .shortcut = {}});
    }
    m_commandCount = commands.size();
    for (const QVariant& each : commands) {
        const QVariantMap command = each.toMap();
        items.append({.id = command.value(QStringLiteral("id")).toString(),
                      .title = command.value(QStringLiteral("title")).toString(),
                      .detail = command.value(QStringLiteral("menu")).toString(),
                      .shortcut = command.value(QStringLiteral("shortcut")).toString()});
    }
    for (const SessionItem& session : SessionItem::all(m_runners.links())) {
        if (!session.summary.archived && !m_tabKeys.contains(session.key())) {
            m_sessions.append(session.reference());
            items.append({.id = session.key(),
                          .title = session.title(),
                          .detail = session.location(),
                          .shortcut = {},
                          .isListedBeforeTyping = false});
        }
    }
    beginResetModel();
    m_results.clear();
    m_search = CommandPaletteSearch(items);
    endResetModel();
    m_query.clear();
    emit queryChanged();
    updateResults();
}

void CommandPalette::setQuery(const QString& query) {
    if (query != m_query) {
        m_query = query;
        emit queryChanged();
        updateResults();
    }
}

void CommandPalette::updateResults() {
    beginResetModel();
    m_results = m_search.rank(m_query, m_history, QDateTime::currentDateTimeUtc());
    endResetModel();
    m_selectedIndex = 0;
    emit selectionChanged();
}

void CommandPalette::select(int index) {
    if (index != m_selectedIndex && index >= 0 && index < m_results.size()) {
        m_selectedIndex = index;
        emit selectionChanged();
    }
}

void CommandPalette::moveSelection(int step) {
    select(std::clamp(m_selectedIndex + step, 0, std::max(0, static_cast<int>(m_results.size()) - 1)));
}

int CommandPalette::choose() {
    if (m_selectedIndex >= m_results.size()) {
        return -1;
    }
    const qsizetype position = m_results.at(m_selectedIndex);
    m_history.record(FuzzyMatcher::foldedText(m_query), m_search.items().at(position).id, QDateTime::currentDateTimeUtc());
    m_history.save(m_historyFile);
    const qsizetype command = position - m_tabKeys.size();
    if (command < 0) {
        if (SessionTab* tab = m_tabs.tab(m_tabKeys.at(position))) {
            m_tabs.select(tab);
        }
        return -1;
    }
    if (command < m_commandCount) {
        return static_cast<int>(command);
    }
    m_tabs.open(m_sessions.at(command - m_commandCount));
    return -1;
}
