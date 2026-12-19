#pragma once

#include "CommandPalette/CommandPaletteSearch.h"
#include "Tabs/SessionTabs.h"

#include <QAbstractListModel>
#include <QList>
#include <QVariantList>
#include <QtQmlIntegration>

// The command palette's results: the open tabs, the menu bar's commands that can run in the window in
// front, and, once something is typed, every session on every runner not already in a tab.
class CommandPalette : public QAbstractListModel {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("The app has one")

    Q_PROPERTY(QString query READ query WRITE setQuery NOTIFY queryChanged)
    Q_PROPERTY(int selectedIndex READ selectedIndex WRITE select NOTIFY selectionChanged)

public:
    enum Role : quint16 { TitleRole = Qt::UserRole + 1, DetailRole, ShortcutRole };

    // `historyFile` keeps what was picked for each search.
    CommandPalette(RunnersStore& runners, SessionTabs& tabs, QString historyFile, QObject* parent = nullptr);

    [[nodiscard]] int rowCount(const QModelIndex& parent = {}) const override;
    [[nodiscard]] QVariant data(const QModelIndex& index, int role) const override;
    [[nodiscard]] QHash<int, QByteArray> roleNames() const override;

    // Opens with the window's commands, each with the `id`, `title`, `menu`, and `shortcut` its menu
    // shows.
    Q_INVOKABLE void begin(const QVariantList& commands);
    Q_INVOKABLE void moveSelection(int step);
    // Goes to the selected tab or session, or answers the place of the command selected among the
    // ones it opened with, for the menu bar to run. Otherwise -1.
    Q_INVOKABLE int choose();

    [[nodiscard]] QString query() const { return m_query; }
    void setQuery(const QString& query);
    [[nodiscard]] int selectedIndex() const { return m_selectedIndex; }
    void select(int index);

signals:
    void queryChanged();
    void selectionChanged();

private:
    void updateResults();

    RunnersStore& m_runners;
    SessionTabs& m_tabs;
    QString m_historyFile;
    SearchPickHistory m_history;
    CommandPaletteSearch m_search;
    // In the search's order: the tabs, the commands, then the sessions.
    QStringList m_tabKeys;
    qsizetype m_commandCount = 0;
    QList<SessionReference> m_sessions;
    QList<qsizetype> m_results;
    QString m_query;
    int m_selectedIndex = 0;
};
