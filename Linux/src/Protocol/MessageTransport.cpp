#include "Protocol/MessageTransport.h"

#include "Protocol/RunnerDial.h"

#include <QCoro/QCoroFuture>
#include <QCoro/QCoroSignal>
#include <QFuture>
#include <QLocalSocket>
#include <QPromise>

#include <utility>

QCoro::Task<NetworkTransport::Connected> NetworkTransport::local(QString socketPath) {
    auto socket = std::make_unique<QLocalSocket>();
    QPromise<bool> answered;
    answered.start();
    const QFuture<bool> connected = answered.future();
    QObject context;
    connect(socket.get(), &QLocalSocket::connected, &context, [&answered] {
        answered.addResult(true);
        answered.finish();
    });
    connect(socket.get(), &QLocalSocket::errorOccurred, &context, [&answered] {
        answered.addResult(false);
        answered.finish();
    });
    socket->connectToServer(socketPath);
    const bool isConnected = co_await connected;
    socket->disconnect(&context);
    if (!isConnected) {
        co_return Failure{.kind = Failure::Kind::Unreachable, .message = {}, .data = {}};
    }
    std::shared_ptr<MessageTransport> transport = std::make_shared<NetworkTransport>(std::move(socket));
    co_return transport;
}

QCoro::Task<NetworkTransport::Connected> NetworkTransport::network(QStringList addresses, QByteArray pin) {
    QList<RunnerAddress> endpoints;
    for (const QString& text : std::as_const(addresses)) {
        if (const std::optional<RunnerAddress> address = RunnerAddress::read(text)) {
            endpoints.append(*address);
        }
    }
    if (endpoints.isEmpty()) {
        co_return Failure{.kind = Failure::Kind::Unreachable, .message = {}, .data = {}};
    }
    RunnerDial dial(endpoints, pin);
    // Queued, so the race can't end before it's waited on.
    QMetaObject::invokeMethod(&dial, &RunnerDial::start, Qt::QueuedConnection);
    co_await qCoro(&dial, &RunnerDial::finished);
    std::unique_ptr<QSslSocket> socket = dial.takeWinner();
    if (!socket) {
        co_return Failure{.kind = dial.foundWrongKey() ? Failure::Kind::WrongKey : Failure::Kind::Unreachable, .message = {}, .data = {}};
    }
    std::shared_ptr<MessageTransport> transport = std::make_shared<NetworkTransport>(std::move(socket));
    co_return transport;
}

NetworkTransport::NetworkTransport(std::unique_ptr<QIODevice> socket) : m_socket(std::move(socket)) {
    connect(m_socket.get(), &QIODevice::readyRead, this, &NetworkTransport::receive);
    if (auto* unixSocket = qobject_cast<QLocalSocket*>(m_socket.get())) {
        connect(unixSocket, &QLocalSocket::disconnected, this, &NetworkTransport::finish);
        connect(unixSocket, &QLocalSocket::errorOccurred, this, &NetworkTransport::finish);
    } else if (auto* tlsSocket = qobject_cast<QSslSocket*>(m_socket.get())) {
        connect(tlsSocket, &QSslSocket::disconnected, this, &NetworkTransport::finish);
        connect(tlsSocket, &QSslSocket::errorOccurred, this, &NetworkTransport::finish);
    }
}

NetworkTransport::~NetworkTransport() {
    // A socket says it disconnected as it's destroyed, when this is already half gone.
    m_socket->disconnect(this);
}

void NetworkTransport::start() {
    receive();
}

void NetworkTransport::send(const QByteArray& message) {
    const std::optional<QByteArray> framed = Frame::encode(message);
    if (!framed || m_isClosed || m_socket->write(*framed) < 0) {
        finish();
    }
}

void NetworkTransport::close() {
    finish();
}

void NetworkTransport::receive() {
    if (m_isClosed || m_socket->bytesAvailable() == 0) {
        return;
    }
    const std::optional<QList<QByteArray>> messages = m_reader.append(m_socket->readAll());
    if (!messages) {
        // A message too large or empty means the other side isn't speaking the protocol.
        finish();
        return;
    }
    if (!messages->isEmpty()) {
        emit received(*messages);
    }
}

void NetworkTransport::finish() {
    if (m_isClosed) {
        return;
    }
    // What arrived just before the connection ended, such as why the runner closed it.
    receive();
    if (m_isClosed) {
        return;
    }
    m_isClosed = true;
    m_socket->disconnect(this);
    m_socket->close();
    emit closed();
}
