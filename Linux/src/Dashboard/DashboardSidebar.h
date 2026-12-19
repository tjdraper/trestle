#pragma once

#include "Dashboard/KeyedRows.h"
#include "Dashboard/SidebarRow.h"

#include <QObject>
#include <QSet>
#include <QtQmlIntegration>

// Favorite projects, what needs you, pins, the archive, and each runner with its projects, and
// which of them the list shows.
class DashboardSidebar : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("The dashboard has one")

    Q_PROPERTY(KeyedRows* rows READ rows CONSTANT)
    Q_PROPERTY(QString chosenKey READ chosenKey NOTIFY placeChanged)

public:
    explicit DashboardSidebar(QObject* parent = nullptr);

    [[nodiscard]] KeyedRows* rows() { return &m_rows; }
    [[nodiscard]] const SidebarPlace& place() const { return m_place; }
    [[nodiscard]] QString chosenKey() const { return m_place.key(); }
    void setPlace(const SidebarPlace& place);

    // Points at the row with this key, or does nothing for a heading's.
    Q_INVOKABLE void choose(const QString& key);
    // To the next place up or down, past any heading.
    Q_INVOKABLE void move(int step);
    // Shows or hides a runner's projects.
    Q_INVOKABLE void toggleRunner(const QString& runnerId);
    Q_INVOKABLE void setRunnerExpanded(const QString& runnerId, bool expanded);

    void refresh(const QList<RunnerLink*>& links);
    // A runner's favorites, in their order, with the one at `key` dropped on the row at
    // `destination`, or empty when that isn't a move within them.
    [[nodiscard]] QStringList favoritesMoving(const QString& key, int destination) const;
    [[nodiscard]] static QString title(const SidebarPlace& place, const QList<RunnerLink*>& links);

signals:
    void placeChanged();
    void expansionChanged();

private:
    [[nodiscard]] const SidebarRow* rowAt(int index) const;

    KeyedRows m_rows;
    SidebarPlace m_place;
    QSet<QString> m_collapsed;
};
