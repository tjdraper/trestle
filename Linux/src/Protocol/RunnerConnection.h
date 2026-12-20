#pragma once

#include "Protocol/DeviceKey.h"
#include "Protocol/MessageTransport.h"
#include "Protocol/Outcome.h"
#include "Protocol/PairingCode.h"
#include "Protocol/RunnerNotification.h"

#include <QCoro/QCoroTask>
#include <QDateTime>
#include <QFuture>
#include <QHash>
#include <QJsonObject>
#include <QObject>
#include <QPromise>
#include <QString>
#include <QTimer>

#include <functional>
#include <memory>
#include <optional>

// What this app says about itself when it connects (spec §3). It always has a person at it.
struct ClientHello {
    QString name;
    QString version;
    QString platform;
};

// What a device keeps to sign in to a runner it paired with.
struct PairedRunner {
    QString name;
    QStringList addresses;
    // SHA-256 of the runner's public key, which every connection is pinned to.
    QByteArray pin;
    QString deviceId;
};

// One connection to a runner, from `hello` until it closes. Requests go out with `call`, and
// everything the runner sends unasked comes through `notified`, in order.
// enable_shared_from_this holds no more than a weak reference.
// NOLINTNEXTLINE(misc-multiple-inheritance)
class RunnerConnection : public QObject, public std::enable_shared_from_this<RunnerConnection> {
    Q_OBJECT

public:
    using Ptr = std::shared_ptr<RunnerConnection>;
    using Answer = Outcome<QJsonObject>;

    struct Pairing {
        PairedRunner runner;
        Ptr connection;
    };

    static constexpr int protocolVersion = 1;

    ~RunnerConnection() override;
    Q_DISABLE_COPY_MOVE(RunnerConnection)

    // Says hello over `transport`, closing it if the runner refuses.
    [[nodiscard]] static QCoro::Task<Outcome<Ptr>> open(std::shared_ptr<MessageTransport> transport, ClientHello hello);
    // Pairs as a new device named `deviceName` with the runner a code names, then signs in. The
    // connection is pinned to the code's key before anything is sent.
    [[nodiscard]] static QCoro::Task<Outcome<Pairing>> pair(PairingCode code, QString deviceName, DeviceKey key, DeviceKey presenceKey,
                                                            ClientHello hello);
    // Connects to a runner this device paired with and signs in.
    [[nodiscard]] static QCoro::Task<Outcome<Ptr>> connectTo(PairedRunner runner, DeviceKey key, ClientHello hello);

    // Sends a request. Its answer comes once, even when the connection closes first. `inOrder` gets
    // it as it arrives, before any notification the runner sent after it, which a caller waiting on
    // the future can't count on.
    QFuture<Answer> call(const QString& method, const QJsonObject& params = {}, std::function<void(const Answer&)> inOrder = {});
    void close();

    // Signs in with a challenge, then keeps the connection alive and signed in for as long as it's
    // open.
    [[nodiscard]] QCoro::Task<Outcome<bool>> signIn(PairedRunner runner, DeviceKey key);

    // Proof that a person is at this device, for opening a pairing window on a runner reached over TLS
    // (spec §5). The presence key is only to be had from the person's password.
    [[nodiscard]] QCoro::Task<Answer> presenceProof(PairedRunner runner, DeviceKey presenceKey);

    // The runner, as it names itself, once `hello` or signing in named it. Over TLS, `hello` leaves
    // it out.
    [[nodiscard]] QString runnerName() const { return m_runnerName; }
    [[nodiscard]] QString runnerVersion() const { return m_runnerVersion; }
    // SHA-256 of its public key, as it says itself, which only a client on the same computer trusts.
    [[nodiscard]] QByteArray runnerKeyHash() const { return m_runnerKeyHash; }
    // True on the Unix socket from `hello` on, and over TLS once signed in.
    [[nodiscard]] bool isSignedIn() const { return m_isSignedIn; }
    [[nodiscard]] bool isClosed() const { return m_isClosed; }
    // Whether the runner sends a session in pieces, its newest first (spec §9).
    [[nodiscard]] bool sendsPieces() const { return m_sendsPieces; }
    // Why the runner said it closed the connection, from `connection/closing`.
    [[nodiscard]] QString closingReason() const { return m_closingReason; }

signals:
    void notified(const RunnerNotification::Any& notification);
    void closed();

private:
    RunnerConnection(std::shared_ptr<MessageTransport> transport, ClientHello hello);
    [[nodiscard]] static Ptr make(std::shared_ptr<MessageTransport> transport, ClientHello hello);

    struct Waiting {
        QPromise<Answer> promise;
        std::function<void(const Answer&)> inOrder;
    };

    static void resolve(Waiting& waiting, const Answer& answer);
    [[nodiscard]] QCoro::Task<std::optional<Failure>> sayHello();
    [[nodiscard]] QCoro::Task<std::optional<Failure>> signInOnce(PairedRunner runner, DeviceKey key);
    QCoro::Task<> keepAlive(PairedRunner runner, DeviceKey key);
    void receive(const QList<QByteArray>& messages);
    // False for anything that isn't an answer or a notification.
    [[nodiscard]] bool receive(const QJsonObject& message);
    void answer(const QJsonObject& message);
    void nameRunner(const QJsonValue& runner);
    void answerAllClosed();
    void finish();

    std::shared_ptr<MessageTransport> m_transport;
    ClientHello m_hello;
    QString m_runnerName;
    QString m_runnerVersion;
    QByteArray m_runnerKeyHash;
    QString m_closingReason;
    QHash<qint64, std::shared_ptr<Waiting>> m_pending;
    qint64 m_lastId = 0;
    QTimer m_keepAlive;
    QDateTime m_renewAt;
    bool m_isSignedIn = false;
    bool m_sendsPieces = false;
    bool m_isClosed = false;
};
