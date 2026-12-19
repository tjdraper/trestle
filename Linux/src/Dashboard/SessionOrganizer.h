#pragma once

#include "Session/SessionItem.h"

#include <QCoro/QCoroTask>
#include <QJsonObject>
#include <QList>
#include <QObject>

// Organizes sessions and projects on whichever runners they belong to. Pins, read state, archive,
// and favorites are kept on the runner, so every device sees the same (§6 of the plan).
class SessionOrganizer : public QObject {
    Q_OBJECT

public:
    using QObject::QObject;

    void pin(const QList<SessionItem>& items, bool pinned);
    // Marking a session unread keeps it so until someone opens it again, on any device.
    void markRead(const QList<SessionItem>& items, bool read);
    void archive(const QList<SessionItem>& items, bool archived);
    // Deletes each session in its harness. Only once a person confirmed it.
    void remove(const QList<SessionItem>& items);
    // Sets the harness's title, so the session has it in a terminal too (§6 of the plan).
    void rename(const SessionItem& item, const QString& title);
    void favorite(RunnerLink& link, const QString& projectId, bool favorite);
    // Shows the new order before the runner answers.
    void orderFavorites(RunnerLink& link, const QStringList& projectIds);

signals:
    // Why a runner didn't do it.
    void failed(const QString& reason);

private:
    struct Request {
        RunnerLink::Ptr link;
        QString method;
        QJsonObject params;
    };

    void organize(const QList<SessionItem>& items, const QString& field, bool value);
    // One at a time, stopping at the first that fails.
    QCoro::Task<> perform(QList<Request> requests);
};
