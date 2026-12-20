#include "Protocol/RunnerConnection.h"

#include "Protocol/JsonReading.h"

#include <QCoro/QCoroFuture>
#include <QJsonArray>
#include <QJsonDocument>

#include <chrono>
#include <utility>

namespace {

using namespace std::chrono_literals;

// The runner closes a TLS connection it hasn't heard from in 90 seconds (spec §13).
constexpr auto pingEvery = 30s;
// How long before a token expires the connection signs in again (spec §4).
constexpr auto renewBefore = 5min;
// Opening a session at its end and asking for the rest (spec §9, In pieces).
const QString pieces = QStringLiteral("pieces");

Failure malformed() {
    return {.kind = Failure::Kind::Malformed, .message = {}, .data = {}};
}

Failure closedFailure() {
    return {.kind = Failure::Kind::Closed, .message = {}, .data = {}};
}

} // namespace

RunnerConnection::RunnerConnection(std::shared_ptr<MessageTransport> transport, ClientHello hello)
    : m_transport(std::move(transport)), m_hello(std::move(hello)) {
    connect(m_transport.get(), &MessageTransport::received, this, qOverload<const QList<QByteArray>&>(&RunnerConnection::receive));
    connect(m_transport.get(), &MessageTransport::closed, this, &RunnerConnection::finish);
    m_keepAlive.setInterval(pingEvery);
}

RunnerConnection::~RunnerConnection() {
    m_transport->disconnect(this);
    m_transport->close();
    answerAllClosed();
}

RunnerConnection::Ptr RunnerConnection::make(std::shared_ptr<MessageTransport> transport, ClientHello hello) {
    // Deleted from the event loop, since the last reference can go while one of its signals is
    // being handled.
    return {new RunnerConnection(std::move(transport), std::move(hello)), [](RunnerConnection* connection) { connection->deleteLater(); }};
}

QCoro::Task<Outcome<RunnerConnection::Ptr>> RunnerConnection::open(std::shared_ptr<MessageTransport> transport, ClientHello hello) {
    const Ptr connection = make(std::move(transport), std::move(hello));
    connection->m_transport->start();
    const std::optional<Failure> failure = co_await connection->sayHello();
    if (failure) {
        connection->close();
        co_return *failure;
    }
    co_return connection;
}

QCoro::Task<Outcome<RunnerConnection::Pairing>> RunnerConnection::pair(PairingCode code, QString deviceName, DeviceKey key,
                                                                       DeviceKey presenceKey, ClientHello hello) {
    const NetworkTransport::Connected transport = co_await NetworkTransport::network(code.addresses, code.pin);
    if (!transport.succeeded()) {
        co_return transport.failure();
    }
    const QString platform = hello.platform;
    const Outcome<Ptr> opened = co_await open(transport.value(), hello);
    if (!opened.succeeded()) {
        co_return opened.failure();
    }
    const Ptr& connection = opened.value();
    const QJsonObject device{
        {QStringLiteral("name"), deviceName}, {QStringLiteral("kind"), QStringLiteral("app")}, {QStringLiteral("platform"), platform}};
    const QJsonObject params{{QStringLiteral("token"), code.token},
                             {QStringLiteral("device"), device},
                             {QStringLiteral("publicKey"), QString::fromLatin1(key.publicKey().toBase64())},
                             {QStringLiteral("presenceKey"), QString::fromLatin1(presenceKey.publicKey().toBase64())}};
    const Answer answer = co_await connection->call(QStringLiteral("pairing/pair"), params);
    if (!answer.succeeded()) {
        connection->close();
        co_return answer.failure();
    }
    const PairedRunner runner{
        .name = answer.value().value(u"runner").toObject().value(u"name").toString(code.name),
        .addresses = code.addresses,
        .pin = code.pin,
        .deviceId = answer.value().value(u"deviceId").toString(),
    };
    const Outcome<bool> signedIn = co_await connection->signIn(runner, key);
    if (!signedIn.succeeded()) {
        connection->close();
        co_return signedIn.failure();
    }
    co_return Pairing{runner, connection};
}

QCoro::Task<Outcome<RunnerConnection::Ptr>> RunnerConnection::connectTo(PairedRunner runner, DeviceKey key, ClientHello hello) {
    const NetworkTransport::Connected transport = co_await NetworkTransport::network(runner.addresses, runner.pin);
    if (!transport.succeeded()) {
        co_return transport.failure();
    }
    const Outcome<Ptr> opened = co_await open(transport.value(), hello);
    if (!opened.succeeded()) {
        co_return opened.failure();
    }
    const Outcome<bool> signedIn = co_await opened.value()->signIn(runner, key);
    if (!signedIn.succeeded()) {
        opened.value()->close();
        co_return signedIn.failure();
    }
    co_return opened.value();
}

QCoro::Task<std::optional<Failure>> RunnerConnection::sayHello() {
    const Ptr self = shared_from_this();
    const QJsonObject client{{QStringLiteral("name"), m_hello.name},
                             {QStringLiteral("version"), m_hello.version},
                             {QStringLiteral("platform"), m_hello.platform}};
    const QJsonObject params{{QStringLiteral("protocolVersion"), protocolVersion},
                             {QStringLiteral("features"), QJsonArray{pieces}},
                             {QStringLiteral("client"), client},
                             {QStringLiteral("interactive"), true}};
    const Answer answer = co_await call(QStringLiteral("hello"), params);
    if (!answer.succeeded()) {
        co_return answer.failure();
    }
    const QJsonObject& hello = answer.value();
    const int version = hello.value(u"protocolVersion").toInt();
    if (version != protocolVersion) {
        co_return Failure{.kind = Failure::Kind::UnsupportedVersion, .code = version, .message = {}, .data = {}};
    }
    if (!hello.value(u"signedIn").isBool()) {
        co_return malformed();
    }
    m_isSignedIn = hello.value(u"signedIn").toBool();
    m_sendsPieces = hello.value(u"features").toArray().contains(pieces);
    nameRunner(hello.value(u"runner"));
    co_return std::nullopt;
}

QFuture<RunnerConnection::Answer> RunnerConnection::call(const QString& method, const QJsonObject& params,
                                                         std::function<void(const Answer&)> inOrder) {
    const auto waiting = std::make_shared<Waiting>();
    waiting->inOrder = std::move(inOrder);
    waiting->promise.start();
    QFuture<Answer> answered = waiting->promise.future();
    if (m_isClosed) {
        resolve(*waiting, closedFailure());
        return answered;
    }
    const qint64 id = ++m_lastId;
    m_pending.insert(id, waiting);
    const QJsonObject request{{QStringLiteral("jsonrpc"), QStringLiteral("2.0")},
                              {QStringLiteral("id"), id},
                              {QStringLiteral("method"), method},
                              {QStringLiteral("params"), params}};
    m_transport->send(QJsonDocument(request).toJson(QJsonDocument::Compact));
    return answered;
}

void RunnerConnection::resolve(Waiting& waiting, const Answer& answer) {
    if (waiting.inOrder) {
        waiting.inOrder(answer);
    }
    waiting.promise.addResult(answer);
    waiting.promise.finish();
}

void RunnerConnection::close() {
    m_transport->close();
    finish();
}

QCoro::Task<Outcome<bool>> RunnerConnection::signIn(PairedRunner runner, DeviceKey key) {
    const Ptr self = shared_from_this();
    const std::optional<Failure> failure = co_await signInOnce(runner, key);
    if (failure) {
        co_return *failure;
    }
    if (!m_isClosed) {
        m_keepAlive.disconnect(this);
        connect(&m_keepAlive, &QTimer::timeout, this, [this, runner, key] { keepAlive(runner, key); });
        m_keepAlive.start();
    }
    co_return true;
}

QCoro::Task<std::optional<Failure>> RunnerConnection::signInOnce(PairedRunner runner, DeviceKey key) {
    const Ptr self = shared_from_this();
    const QJsonObject ask{{QStringLiteral("deviceId"), runner.deviceId}, {QStringLiteral("purpose"), QStringLiteral("signIn")}};
    const Answer challenge = co_await call(QStringLiteral("auth/challenge"), ask);
    if (!challenge.succeeded()) {
        co_return challenge.failure();
    }
    const QByteArray signature = key.sign(signInStatement(runner.pin, runner.deviceId, challenge.value().value(u"nonce").toString()));
    if (signature.isEmpty()) {
        co_return Failure{.kind = Failure::Kind::DeviceKey, .message = {}, .data = {}};
    }
    const QJsonObject app{{QStringLiteral("version"), m_hello.version},
                          {QStringLiteral("build"), m_hello.version},
                          {QStringLiteral("expiresAt"), QJsonValue::Null}};
    const QJsonObject proof{{QStringLiteral("deviceId"), runner.deviceId},
                            {QStringLiteral("challengeId"), challenge.value().value(u"challengeId")},
                            {QStringLiteral("signature"), QString::fromLatin1(signature.toBase64())},
                            {QStringLiteral("app"), app}};
    const Answer answer = co_await call(QStringLiteral("auth/signIn"), proof);
    if (!answer.succeeded()) {
        co_return answer.failure();
    }
    m_isSignedIn = true;
    nameRunner(answer.value().value(u"runner"));
    m_renewAt = JsonReading::time(answer.value().value(u"expiresAt")).addDuration(-renewBefore);
    co_return std::nullopt;
}

QCoro::Task<RunnerConnection::Answer> RunnerConnection::presenceProof(PairedRunner runner, DeviceKey presenceKey) {
    const Ptr self = shared_from_this();
    const QJsonObject ask{{QStringLiteral("deviceId"), runner.deviceId}, {QStringLiteral("purpose"), QStringLiteral("presence")}};
    const Answer challenge = co_await call(QStringLiteral("auth/challenge"), ask);
    if (!challenge.succeeded()) {
        co_return challenge.failure();
    }
    const QString nonce = challenge.value().value(u"nonce").toString();
    const QByteArray signature = presenceKey.sign(presenceStatement(runner.pin, runner.deviceId, nonce, QStringLiteral("pairing/open")));
    if (signature.isEmpty()) {
        co_return Failure{.kind = Failure::Kind::DeviceKey, .message = {}, .data = {}};
    }
    co_return QJsonObject{{QStringLiteral("kind"), QStringLiteral("deviceKey")},
                          {QStringLiteral("challengeId"), challenge.value().value(u"challengeId")},
                          {QStringLiteral("signature"), QString::fromLatin1(signature.toBase64())}};
}

QCoro::Task<> RunnerConnection::keepAlive(PairedRunner runner, DeviceKey key) {
    const Ptr self = shared_from_this();
    if (m_renewAt.isValid() && QDateTime::currentDateTimeUtc() >= m_renewAt) {
        // When this fails, the runner closes the connection once the token expires, with
        // connection/closing saying so.
        co_await signInOnce(runner, key);
    } else {
        co_await call(QStringLiteral("ping"));
    }
}

void RunnerConnection::receive(const QList<QByteArray>& messages) {
    // A handler can drop the last reference to this connection.
    const Ptr self = weak_from_this().lock();
    for (const QByteArray& body : messages) {
        if (m_isClosed) {
            return;
        }
        const QJsonDocument message = QJsonDocument::fromJson(body);
        if (!message.isObject() || !receive(message.object())) {
            close();
            return;
        }
    }
}

bool RunnerConnection::receive(const QJsonObject& message) {
    const QJsonValue method = message.value(u"method");
    if (method.isString()) {
        const RunnerNotification::Any notification = RunnerNotification::read(method.toString(), message.value(u"params").toObject());
        if (const auto* closing = std::get_if<RunnerNotification::Closing>(&notification)) {
            m_closingReason = closing->reason;
        }
        emit notified(notification);
        return true;
    }
    if (!method.isUndefined() && !method.isNull()) {
        return false;
    }
    answer(message);
    return true;
}

void RunnerConnection::answer(const QJsonObject& message) {
    const std::shared_ptr<Waiting> waiting = m_pending.take(message.value(u"id").toInteger());
    if (!waiting) {
        return;
    }
    const QJsonValue error = message.value(u"error");
    if (!error.isObject()) {
        resolve(*waiting, message.value(u"result").toObject());
        return;
    }
    const QJsonObject refusal = error.toObject();
    resolve(*waiting, Failure{.kind = Failure::Kind::Refused,
                              .code = refusal.value(u"code").toInt(),
                              .message = refusal.value(u"message").toString(),
                              .data = refusal.value(u"data")});
}

void RunnerConnection::nameRunner(const QJsonValue& runner) {
    if (runner.isObject()) {
        m_runnerName = runner.toObject().value(u"name").toString();
        m_runnerVersion = runner.toObject().value(u"version").toString();
        m_runnerKeyHash = JsonReading::keyHash(runner.toObject().value(u"keyHash"));
    }
}

void RunnerConnection::answerAllClosed() {
    const auto unanswered = std::exchange(m_pending, {});
    for (const auto& waiting : unanswered) {
        resolve(*waiting, closedFailure());
    }
}

void RunnerConnection::finish() {
    if (m_isClosed) {
        return;
    }
    m_isClosed = true;
    m_keepAlive.stop();
    answerAllClosed();
    emit closed();
}
