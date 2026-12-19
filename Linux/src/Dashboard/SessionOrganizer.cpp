#include "Dashboard/SessionOrganizer.h"

#include "Runners/FailureText.h"

#include <QJsonArray>
#include <QPointer>

void SessionOrganizer::pin(const QList<SessionItem>& items, bool pinned) {
    organize(items, QStringLiteral("pinned"), pinned);
}

void SessionOrganizer::markRead(const QList<SessionItem>& items, bool read) {
    organize(items, QStringLiteral("read"), read);
}

void SessionOrganizer::archive(const QList<SessionItem>& items, bool archived) {
    organize(items, QStringLiteral("archived"), archived);
}

void SessionOrganizer::organize(const QList<SessionItem>& items, const QString& field, bool value) {
    QList<Request> requests;
    for (const SessionItem& item : items) {
        requests.append({.link = item.link,
                         .method = QStringLiteral("session/organize"),
                         .params = {{QStringLiteral("sessionId"), item.summary.sessionId}, {field, value}}});
    }
    perform(requests);
}

void SessionOrganizer::remove(const QList<SessionItem>& items) {
    QList<Request> requests;
    for (const SessionItem& item : items) {
        requests.append({.link = item.link,
                         .method = QStringLiteral("session/delete"),
                         .params = {{QStringLiteral("sessionId"), item.summary.sessionId}}});
    }
    perform(requests);
}

void SessionOrganizer::rename(const SessionItem& item, const QString& title) {
    perform({{.link = item.link,
              .method = QStringLiteral("session/setTitle"),
              .params = {{QStringLiteral("sessionId"), item.summary.sessionId}, {QStringLiteral("title"), title}}}});
}

void SessionOrganizer::favorite(RunnerLink& link, const QString& projectId, bool favorite) {
    perform({{.link = link.shared_from_this(),
              .method = QStringLiteral("projects/organize"),
              .params = {{QStringLiteral("projectId"), projectId}, {QStringLiteral("favorite"), favorite}}}});
}

void SessionOrganizer::orderFavorites(RunnerLink& link, const QStringList& projectIds) {
    link.sessions().reorderFavorites(projectIds);
    perform({{.link = link.shared_from_this(),
              .method = QStringLiteral("projects/orderFavorites"),
              .params = {{QStringLiteral("projectIds"), QJsonArray::fromStringList(projectIds)}}}});
}

QCoro::Task<> SessionOrganizer::perform(QList<Request> requests) {
    const QPointer<SessionOrganizer> self = this;
    for (const Request& request : std::as_const(requests)) {
        const std::optional<Failure> failure = co_await request.link->ask(request.method, request.params);
        if (failure) {
            if (!self.isNull()) {
                emit failed(describeFailure(*failure));
            }
            co_return;
        }
    }
}
