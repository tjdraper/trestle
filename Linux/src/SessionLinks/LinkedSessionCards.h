#pragma once

#include "Runners/RunnersStore.h"

#include <QHash>
#include <QJsonObject>
#include <QObject>

// The title and status of each session a transcript links to (spec §17), for the transcript to draw
// its link as a card, sent again whenever they change.
class LinkedSessionCards : public QObject {
    Q_OBJECT

public:
    explicit LinkedSessionCards(RunnersStore& runners, QObject* parent = nullptr);

    // Sends the link's card now, since a page loaded again asks afresh, then whenever it changes.
    void watch(const QString& url);

signals:
    // A message for the page.
    void send(const QJsonObject& message);

private:
    void followRunners();
    void sendChanges();
    [[nodiscard]] QJsonObject card(const QString& url) const;

    RunnersStore& m_runners;
    // What was last sent for each link.
    QHash<QString, QJsonObject> m_sent;
};
