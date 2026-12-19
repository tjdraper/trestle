#pragma once

#include "Protocol/MessageTransport.h"

#include <QJsonObject>
#include <QList>
#include <QString>
#include <QStringList>

// One exchange from `Protocol/fixtures/` (spec §16).
struct Fixture {
    struct Step {
        QString connection;
        bool isFromRunner = false;
        QJsonObject message;
    };

    QList<Step> exchange;

    [[nodiscard]] static Fixture load(const QString& name);
    [[nodiscard]] static QStringList names();
};

// Plays one connection of a fixture as the runner. Each request the client sends has to be the
// fixture's next client message on that connection, by method, and gets the runner's messages that
// follow it, with the answer's ID changed to the request's.
class FixtureTransport : public MessageTransport {
    Q_OBJECT

public:
    FixtureTransport(const Fixture& fixture, const QString& connection);

    void start() override {}
    void send(const QByteArray& message) override;
    void close() override;

    // Every request the client sent.
    QList<QJsonObject> sent;
    // Where the client parted from the script, if it did.
    QString mismatch;

private:
    QList<Fixture::Step> m_steps;
    bool m_isClosed = false;
};
