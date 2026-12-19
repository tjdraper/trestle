#pragma once

#include "Protocol/RunnerConnection.h"
#include "Protocol/SessionSummary.h"

#include <QCoro/QCoroTask>
#include <QHash>
#include <QObject>
#include <QSet>

#include <optional>

// One runner's projects and sessions, as it last listed them, kept current by its notifications.
// They stay while the runner is unreachable, so the dashboard keeps showing them.
class RunnerSessions : public QObject {
    Q_OBJECT

public:
    using QObject::QObject;

    // Lists everything, subscribing to changes from now on. The caller keeps this object.
    [[nodiscard]] QCoro::Task<std::optional<Failure>> load(RunnerConnection::Ptr connection);
    void receive(const RunnerNotification::Any& notification, const RunnerConnection::Ptr& connection);

    [[nodiscard]] const QList<Project>& projects() const { return m_projects; }
    [[nodiscard]] const QHash<QString, SessionSummary>& byId() const { return m_byId; }
    // The runner's favorites, in their order, since it lists them first.
    [[nodiscard]] QList<Project> favorites() const;
    [[nodiscard]] std::optional<Project> project(const QString& projectId) const;
    [[nodiscard]] std::optional<SessionSummary> session(const QString& sessionId) const;

    // Puts the favorites in a new order before the runner answers, as a drag did.
    void reorderFavorites(const QStringList& projectIds);

signals:
    void changed();

private:
    QFuture<RunnerConnection::Answer> loadProjects(const RunnerConnection::Ptr& connection);

    QList<Project> m_projects;
    QHash<QString, SessionSummary> m_byId;
    // What the list under way has held so far, changes that came between its pages included.
    QSet<QString> m_listed;
};
