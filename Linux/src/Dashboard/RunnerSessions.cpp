#include "Dashboard/RunnerSessions.h"

#include <QCoro/QCoroFuture>
#include <QJsonArray>

#include <algorithm>
#include <utility>

QCoro::Task<std::optional<Failure>> RunnerSessions::load(RunnerConnection::Ptr connection) {
    m_listed.clear();
    QString cursor;
    do {
        // Each page is applied as it arrives, so a change the runner sends after it isn't undone.
        QJsonObject params;
        if (cursor.isEmpty()) {
            params.insert(u"subscribe", true);
        } else {
            params.insert(u"cursor", cursor);
        }
        // Made before it's waited for, as GCC 11 needs for a call given a lambda.
        const QFuture<RunnerConnection::Answer> asking =
            connection->call(QStringLiteral("sessions/list"), params, [this](const RunnerConnection::Answer& answer) {
                if (!answer.succeeded()) {
                    return;
                }
                for (const auto& value : answer.value().value(u"sessions").toArray()) {
                    if (const std::optional<SessionSummary> summary = SessionSummary::read(value.toObject())) {
                        m_byId.insert(summary->sessionId, *summary);
                        m_listed.insert(summary->sessionId);
                    }
                }
            });
        const RunnerConnection::Answer page = co_await asking;
        if (!page.succeeded()) {
            co_return page.failure();
        }
        cursor = page.value().value(u"nextCursor").toString();
    } while (!cursor.isEmpty());
    m_byId.removeIf([this](const std::pair<const QString&, SessionSummary&>& entry) { return !m_listed.contains(entry.first); });
    const RunnerConnection::Answer projects = co_await loadProjects(connection);
    if (!projects.succeeded()) {
        co_return projects.failure();
    }
    co_return std::nullopt;
}

QFuture<RunnerConnection::Answer> RunnerSessions::loadProjects(const RunnerConnection::Ptr& connection) {
    return connection->call(QStringLiteral("projects/list"), {}, [this](const RunnerConnection::Answer& answer) {
        if (answer.succeeded()) {
            m_projects = Project::readList(answer.value());
            emit changed();
        }
    });
}

void RunnerSessions::receive(const RunnerNotification::Any& notification, const RunnerConnection::Ptr& connection) {
    if (const auto* projects = std::get_if<RunnerNotification::ProjectsChanged>(&notification)) {
        m_projects = projects->projects;
        emit changed();
    } else if (const auto* sessions = std::get_if<RunnerNotification::SessionsChanged>(&notification)) {
        for (const SessionSummary& summary : sessions->changed) {
            m_byId.insert(summary.sessionId, summary);
            m_listed.insert(summary.sessionId);
        }
        for (const QString& sessionId : sessions->removed) {
            m_byId.remove(sessionId);
            m_listed.remove(sessionId);
        }
        emit changed();
        // Such as a project a session in a terminal just added.
        const auto isUnknown = [this](const SessionSummary& summary) {
            return !summary.projectId.isEmpty() && !project(summary.projectId);
        };
        if (std::ranges::any_of(sessions->changed, isUnknown)) {
            loadProjects(connection);
        }
    }
}

QList<Project> RunnerSessions::favorites() const {
    QList<Project> favorites = m_projects;
    favorites.removeIf([](const Project& project) { return !project.favorite; });
    return favorites;
}

std::optional<Project> RunnerSessions::project(const QString& projectId) const {
    const auto found = std::ranges::find(m_projects, projectId, &Project::projectId);
    return found == m_projects.end() ? std::nullopt : std::optional(*found);
}

std::optional<SessionSummary> RunnerSessions::session(const QString& sessionId) const {
    const auto found = m_byId.constFind(sessionId);
    return found == m_byId.constEnd() ? std::nullopt : std::optional(*found);
}

void RunnerSessions::reorderFavorites(const QStringList& projectIds) {
    QList<Project> ordered;
    for (const QString& projectId : projectIds) {
        if (const std::optional<Project> favorite = project(projectId)) {
            ordered.append(*favorite);
        }
    }
    for (const Project& other : std::as_const(m_projects)) {
        if (!projectIds.contains(other.projectId)) {
            ordered.append(other);
        }
    }
    m_projects = std::move(ordered);
    emit changed();
}
