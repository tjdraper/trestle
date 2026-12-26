#pragma once

#include "Dashboard/RunnerSessions.h"
#include "Notifications/RunnerNotifications.h"
#include "Pairing/DeviceRow.h"
#include "Protocol/RunnerConnection.h"
#include "Protocol/RunnerStatus.h"
#include "Runners/LineForms/LineForms.h"
#include "Runners/Login/LineLogin.h"
#include "Runners/Login/LineRow.h"

#include <QCoro/QCoroTask>
#include <QHash>
#include <QList>
#include <QObject>
#include <QSet>
#include <QString>
#include <QtQmlIntegration>

#include <chrono>
#include <functional>
#include <memory>
#include <optional>

struct DeviceCredential;

// The app's connection to one runner: it keeps the connection open, reconnecting when the runner
// comes back, and holds what the runner last said about itself.
// enable_shared_from_this holds no more than a weak reference.
// NOLINTNEXTLINE(misc-multiple-inheritance)
class RunnerLink : public QObject, public std::enable_shared_from_this<RunnerLink> {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("RunnersStore makes these")

    Q_PROPERTY(QString linkId READ linkId CONSTANT)
    Q_PROPERTY(QString name READ name NOTIFY statusChanged)
    Q_PROPERTY(QString version READ version NOTIFY statusChanged)
    Q_PROPERTY(bool isLocal READ isLocal CONSTANT)
    Q_PROPERTY(bool canOpenPairing READ canOpenPairing CONSTANT)
    Q_PROPERTY(RunnerLink::Status status READ status NOTIFY statusChanged)
    Q_PROPERTY(bool isConnected READ isConnected NOTIFY statusChanged)
    Q_PROPERTY(QString statusSummary READ statusSummary NOTIFY statusChanged)
    Q_PROPERTY(QString statusDetail READ statusDetail NOTIFY statusChanged)
    Q_PROPERTY(QList<LineRow> lines READ lines NOTIFY linesChanged)
    Q_PROPERTY(QString loginFailure READ loginFailure NOTIFY loginChanged)
    Q_PROPERTY(LineLogin* login READ login NOTIFY loginChanged)
    Q_PROPERTY(QList<DeviceRow> devices READ devices NOTIFY devicesChanged)
    Q_PROPERTY(QString devicesFailure READ devicesFailure NOTIFY devicesChanged)
    Q_PROPERTY(RunnerNotifications* notifications READ notifications CONSTANT)
    Q_PROPERTY(LineForms* lineForms READ lineForms CONSTANT)

public:
    using Ptr = std::shared_ptr<RunnerLink>;
    using Connect = std::function<QCoro::Task<Outcome<RunnerConnection::Ptr>>()>;

    enum class Status : quint8 {
        Connecting,
        Connected,
        // Not answering, and tried again after a while.
        Unreachable,
        // The runner won't take this device back, such as after revoking it. Not tried again.
        Refused,
        // The runner and this app speak versions of the protocol that don't work together. Tried
        // again after a while, since updating either one fixes it.
        Incompatible,
    };
    Q_ENUM(Status)

    // The runner on this computer, through its Unix socket, with no pairing.
    [[nodiscard]] static Ptr local();
    [[nodiscard]] static Ptr paired(const DeviceCredential& credential);
    [[nodiscard]] static QString idFor(const QByteArray& pin);
    // What proving a person is here to a paired runner takes.
    struct Presence {
        PairedRunner runner;
        QByteArray sealedKey;
    };

    // Tests pass their own way to connect.
    [[nodiscard]] static Ptr make(const QString& linkId, const QString& name, bool isLocal, Connect connect,
                                  std::optional<Presence> presence = std::nullopt);

    // Starts connecting, and keeps reconnecting until `stop`.
    void start(const RunnerConnection::Ptr& adopted = nullptr);
    void stop();
    // Connects again now, such as after the runner was installed or a person asked.
    Q_INVOKABLE void reconnect();
    // Tells the runner, now and each time it connects, whether someone is using this computer, so it
    // holds back pushes to their iPhone and iPad (spec §12).
    void setAtComputer(bool isAtComputer);
    // Whether this app shows an alert, rather than a terminal on the same runner that the person used
    // later. It does when the runner can't say, such as an older one. `sessionId` is empty for a form
    // outside any session.
    [[nodiscard]] QCoro::Task<bool> shouldShowAlert(bool needsYou, QString sessionId);

    // Lists the lines again, which has the runner check again for a harness that was missing or too
    // old.
    Q_INVOKABLE void recheckLines();
    // Only a person's choice in the app's own interface calls this (spec §5).
    Q_INVOKABLE void updateHarness(const QString& lineId);
    Q_INVOKABLE void startLogin(const QString& lineId);
    Q_INVOKABLE void sendLoginInput(const QString& text);
    Q_INVOKABLE void endLogin();
    Q_INVOKABLE void revoke(const QString& deviceId);

    [[nodiscard]] QCoro::Task<std::optional<Failure>> update(RunnerSettings changed);
    // Asks the runner for something whose answer holds nothing to read, and says why it failed.
    [[nodiscard]] QCoro::Task<std::optional<Failure>> ask(QString method, QJsonObject params);

    [[nodiscard]] QString linkId() const { return m_linkId; }
    [[nodiscard]] QString name() const { return m_name; }
    [[nodiscard]] QString version() const { return m_version; }
    [[nodiscard]] bool isLocal() const { return m_isLocal; }
    // Whether this device can prove to the runner that a person is here, which a runner paired before
    // the app kept presence keys can't be shown.
    [[nodiscard]] bool canOpenPairing() const { return m_isLocal || m_presence.has_value(); }
    [[nodiscard]] const std::optional<Presence>& presence() const { return m_presence; }
    [[nodiscard]] Status status() const { return m_status; }
    // While incompatible, whether it's the runner that's newer, so this app needs updating.
    [[nodiscard]] bool isRunnerNewer() const { return m_isRunnerNewer; }
    [[nodiscard]] bool isConnected() const { return m_status == Status::Connected; }
    [[nodiscard]] QString statusSummary() const;
    [[nodiscard]] QString statusDetail() const;
    [[nodiscard]] QList<LineRow> lines() const;
    [[nodiscard]] std::optional<Line> line(const QString& lineId) const;
    [[nodiscard]] LineLogin* login() const { return m_login; }
    // The line it logs in, while there's a login.
    [[nodiscard]] QString loginLineId() const { return m_loginLineId; }
    [[nodiscard]] QString loginFailure() const { return m_loginFailure; }
    [[nodiscard]] QList<DeviceRow> devices() const;
    [[nodiscard]] QString devicesFailure() const { return m_devicesFailure; }
    [[nodiscard]] const std::optional<RunnerSettings>& settings() const { return m_settings; }
    // What the runner last said about itself, or nothing from one that hasn't answered.
    [[nodiscard]] const std::optional<RunnerStatus>& runnerStatus() const { return m_runnerStatus; }
    [[nodiscard]] RunnerSessions& sessions() { return m_sessions; }
    [[nodiscard]] RunnerNotifications* notifications() { return &m_notifications; }
    [[nodiscard]] LineForms* lineForms() { return &m_lineForms; }
    // SHA-256 of the runner's public key, or empty for this computer's until it has connected.
    [[nodiscard]] QByteArray pin() const;
    // Null while the runner isn't connected.
    [[nodiscard]] RunnerConnection::Ptr connection() const { return isConnected() ? m_connection : nullptr; }

signals:
    void statusChanged();
    void linesChanged();
    void devicesChanged();
    void settingsChanged();
    void runnerStatusChanged();
    void loginChanged();
    // Everything the runner sends unasked, in order, for whoever follows a session on it.
    void notified(const RunnerNotification::Any& notification);
    // A device paired through a window on this runner.
    void devicePaired(const QString& pairingId, const QString& deviceName);

private:
    RunnerLink(QString linkId, QString name, bool isLocal, Connect connect);

    QCoro::Task<> keepConnected(RunnerConnection::Ptr adopted);
    // Loads what the app shows, then applies the runner's notifications until the connection ends.
    [[nodiscard]] QCoro::Task<std::optional<Failure>> follow(RunnerConnection::Ptr connection);
    QCoro::Task<> askForHarnessUpdate(QString lineId);
    QCoro::Task<> askForLogin(QString lineId);
    QCoro::Task<> passLoginInput(QString text);
    QCoro::Task<> askToRevoke(QString deviceId);

    void receive(const RunnerNotification::Any& notification);
    QFuture<RunnerConnection::Answer> loadLines(const RunnerConnection::Ptr& connection);
    QFuture<RunnerConnection::Answer> loadSettings(const RunnerConnection::Ptr& connection);
    QFuture<RunnerConnection::Answer> loadDevices(const RunnerConnection::Ptr& connection);
    void loadRunnerStatus(const RunnerConnection::Ptr& connection);
    void sendAtComputer();
    void fail(const Failure& failure);
    void setStatus(Status status, const QString& detail = {});
    void dropLogin();
    [[nodiscard]] QString incompatibilityText(bool runnerIsNewer) const;

    QString m_linkId;
    QString m_name;
    QString m_version;
    bool m_isLocal = false;
    Connect m_connect;
    std::optional<Presence> m_presence;
    // Goes up with every start and stop, so a loop waiting on an earlier one ends.
    int m_attempt = 0;
    bool m_isAtComputer = false;
    Status m_status = Status::Connecting;
    bool m_isRunnerNewer = false;
    QString m_statusDetail;
    RunnerConnection::Ptr m_connection;
    QList<Line> m_lines;
    QSet<QString> m_updating;
    QHash<QString, QString> m_updateFailures;
    LineLogin* m_login = nullptr;
    QString m_loginLineId;
    QString m_loginFailure;
    QList<Device> m_devices;
    QString m_devicesFailure;
    std::optional<RunnerSettings> m_settings;
    std::optional<RunnerStatus> m_runnerStatus;
    RunnerSessions m_sessions;
    RunnerNotifications m_notifications;
    LineForms m_lineForms;
    QByteArray m_localPin;
};
