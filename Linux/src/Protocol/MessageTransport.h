#pragma once

#include "Protocol/Frame.h"
#include "Protocol/Outcome.h"

#include <QCoro/QCoroTask>
#include <QIODevice>
#include <QObject>
#include <QStringList>

#include <memory>

// Carries whole messages to and from a runner. NetworkTransport is the real one, and tests play
// fixtures through their own.
class MessageTransport : public QObject {
    Q_OBJECT

public:
    using QObject::QObject;

    // Delivers what has arrived, and everything from then on. Connect to the signals first.
    virtual void start() = 0;
    virtual void send(const QByteArray& message) = 0;
    virtual void close() = 0;

signals:
    // The messages that arrived together.
    void received(const QList<QByteArray>& messages);
    // Once, when the connection ends for any reason, `close` included.
    void closed();
};

// A connection to a runner's Unix socket, or over TLS to one of its addresses.
class NetworkTransport : public MessageTransport {
    Q_OBJECT

public:
    using Connected = Outcome<std::shared_ptr<MessageTransport>>;

    // Connects to the runner on this computer, through the socket in its data directory.
    [[nodiscard]] static QCoro::Task<Connected> local(QString socketPath);

    // Connects over TLS 1.3 to whichever of a runner's addresses answers first with the pinned key.
    // Every address is tried at once, since a LAN address answers only on its LAN and a Tailscale
    // address only while Tailscale is up. Nothing is sent to a runner with another key.
    [[nodiscard]] static QCoro::Task<Connected> network(QStringList addresses, QByteArray pin);

    // Takes a socket that's already connected.
    explicit NetworkTransport(std::unique_ptr<QIODevice> socket);
    ~NetworkTransport() override;
    Q_DISABLE_COPY_MOVE(NetworkTransport)

    void start() override;
    void send(const QByteArray& message) override;
    void close() override;

private:
    void receive();
    void finish();

    std::unique_ptr<QIODevice> m_socket;
    Frame::Reader m_reader;
    bool m_isClosed = false;
};
