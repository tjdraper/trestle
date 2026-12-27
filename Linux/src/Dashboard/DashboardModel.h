#pragma once

#include "Dashboard/DashboardFilters.h"
#include "Dashboard/DashboardSearch.h"
#include "Dashboard/DashboardSelection.h"
#include "Dashboard/DashboardSidebar.h"
#include "Shared/KeyedRows.h"
#include "Runners/RunnersStore.h"
#include "Session/SessionItem.h"

#include <QObject>
#include <QSettings>
#include <QStringList>
#include <QTimer>
#include <QtQmlIntegration>

// What the dashboard shows: where the sidebar points, the filters, the search, and the sessions
// they let through.
class DashboardModel : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("The app has one")

    Q_PROPERTY(RunnersStore* runners READ runners CONSTANT)
    Q_PROPERTY(DashboardSidebar* sidebar READ sidebar CONSTANT)
    Q_PROPERTY(DashboardFilters* filters READ filters CONSTANT)
    Q_PROPERTY(KeyedRows* sessions READ sessions CONSTANT)
    Q_PROPERTY(QString query READ query WRITE setQuery NOTIFY queryChanged)
    Q_PROPERTY(QVariantList importedSources READ importedSources NOTIFY importedSourcesChanged)
    Q_PROPERTY(QString emptyTitle READ emptyTitle NOTIFY listed)
    Q_PROPERTY(QStringList selection READ selection NOTIFY selectionChanged)
    Q_PROPERTY(int cursorRow READ cursorRow NOTIFY selectionChanged)
    Q_PROPERTY(QString renamingKey READ renamingKey NOTIFY renamingChanged)
    Q_PROPERTY(bool isSidebarShown READ isSidebarShown WRITE setSidebarShown NOTIFY sidebarShownChanged)
    Q_PROPERTY(int sidebarWidth READ sidebarWidth WRITE setSidebarWidth NOTIFY sidebarWidthChanged)

public:
    DashboardModel(RunnersStore& runners, QSettings& settings, QObject* parent = nullptr);

    [[nodiscard]] RunnersStore* runners() { return &m_runners; }
    [[nodiscard]] DashboardSidebar* sidebar() { return &m_sidebar; }
    [[nodiscard]] DashboardFilters* filters() { return &m_filters; }
    [[nodiscard]] KeyedRows* sessions() { return &m_sessions; }

    [[nodiscard]] QString query() const { return m_query; }
    void setQuery(const QString& query);
    [[nodiscard]] bool isSearching() const { return !m_query.trimmed().isEmpty(); }
    // What sessions were imported from, each a `lineId` and a `name`, for the agent filter.
    [[nodiscard]] QVariantList importedSources() const { return m_importedSources; }
    // What the list says in its place while it has nothing to show, or empty.
    [[nodiscard]] QString emptyTitle() const;

    [[nodiscard]] QStringList selection() const { return m_selection.keys(); }
    [[nodiscard]] int cursorRow() const { return m_sessions.indexOf(m_selection.cursor()); }
    Q_INVOKABLE void click(const QString& key, bool extending, bool toggling);
    // A context menu acts on the whole selection when its row is part of it, as in a file manager.
    Q_INVOKABLE void selectForMenu(const QString& key);
    Q_INVOKABLE void moveSelection(int step, bool extending);
    Q_INVOKABLE void selectAll();

    // The selected sessions, in the list's order.
    [[nodiscard]] QList<SessionItem> selectedItems() const;
    // The session's reference, at the message a search matched in it.
    [[nodiscard]] SessionReference reference(const SessionItem& item) const;

    [[nodiscard]] QString renamingKey() const { return m_renamingKey; }
    void setRenamingKey(const QString& key);

    [[nodiscard]] bool isSidebarShown() const;
    void setSidebarShown(bool shown);
    [[nodiscard]] int sidebarWidth() const;
    void setSidebarWidth(int width);

    // Lists everything again, such as when the window comes forward on another day.
    Q_INVOKABLE void refresh();

signals:
    void queryChanged();
    void listed();
    void importedSourcesChanged();
    void selectionChanged();
    void renamingChanged();
    void sidebarShownChanged();
    void sidebarWidthChanged();
    // A person asked to search, from anywhere.
    void searchFocusRequested();

private:
    void followRunners();
    // Once, however many changes come together.
    void refreshSoon();
    void narrowed();
    void searchAgain();
    void list(bool startsOver);
    void findImportedSources();
    [[nodiscard]] QList<KeyedRows::Row> sessionRows();
    [[nodiscard]] QList<KeyedRows::Row> searchRows();
    [[nodiscard]] bool isInPlace(const SessionItem& item) const;
    // The filters search sends to one runner, or none when nothing on it can match.
    [[nodiscard]] std::optional<SessionFilter> searchFilter(const RunnerLink& link) const;

    RunnersStore& m_runners;
    QSettings& m_settings;
    DashboardSidebar m_sidebar;
    DashboardFilters m_filters;
    DashboardSearch m_search;
    KeyedRows m_sessions;
    // Behind the rows, by key.
    QHash<QString, SessionItem> m_items;
    QHash<QString, QString> m_matches;
    DashboardSelection m_selection;
    QVariantList m_importedSources;
    QString m_query;
    QString m_renamingKey;
    QTimer m_refresh;
};
