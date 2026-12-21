#pragma once

#include "Protocol/DeviceNotifications.h"
#include "Protocol/RunnerConnection.h"

#include <QCoro/QCoroTask>
#include <QFuture>
#include <QObject>
#include <QString>
#include <QtQmlIntegration>

#include <functional>
#include <optional>

// This device's notifications from one runner, which keeps the choice, and the runner's key for
// Apple's push service (spec §12).
class RunnerNotifications : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("A runner's link has one")

    Q_PROPERTY(bool isLoaded READ isLoaded NOTIFY changed)
    // The runner is older than notifications.
    Q_PROPERTY(bool isTooOld READ isTooOld NOTIFY changed)
    Q_PROPERTY(bool needsYou READ needsYou NOTIFY changed)
    Q_PROPERTY(bool finished READ finished NOTIFY changed)
    Q_PROPERTY(QString pushKeyId READ pushKeyId NOTIFY changed)
    Q_PROPERTY(QString failure READ failure NOTIFY changed)

public:
    // The link's connection, or null while it isn't connected.
    using Connection = std::function<RunnerConnection::Ptr()>;

    explicit RunnerNotifications(Connection connection, QObject* parent = nullptr);

    // Asks the runner what it has for this device. The link calls this on every connection.
    QFuture<RunnerConnection::Answer> load(const RunnerConnection::Ptr& connection);
    // Asks again, since another device may have given the runner its key since this one connected.
    Q_INVOKABLE void reload();
    Q_INVOKABLE void choose(bool needsYou, bool finished);
    // `key` is the text of Apple's `.p8` file, which the app keeps no copy of.
    [[nodiscard]] QCoro::Task<std::optional<Failure>> setKey(QString key, QString keyId, QString teamId);
    [[nodiscard]] QCoro::Task<std::optional<Failure>> removeKey();

    [[nodiscard]] bool isLoaded() const { return m_current.has_value(); }
    [[nodiscard]] bool isTooOld() const { return m_isTooOld; }
    // Everything, until the runner says otherwise.
    [[nodiscard]] NotificationChoices choices() const { return m_current ? m_current->choices : NotificationChoices(); }
    [[nodiscard]] bool needsYou() const { return choices().needsYou; }
    [[nodiscard]] bool finished() const { return choices().finished; }
    [[nodiscard]] QString pushKeyId() const { return m_current ? m_current->pushKeyId : QString(); }
    [[nodiscard]] QString failure() const { return m_failure; }

signals:
    void changed();

private:
    QCoro::Task<> askToChoose(NotificationChoices chosen);
    [[nodiscard]] QCoro::Task<std::optional<Failure>> ask(QString method, QJsonObject params);
    void apply(const RunnerConnection::Answer& answer);

    Connection m_connection;
    std::optional<DeviceNotifications> m_current;
    bool m_isTooOld = false;
    QString m_failure;
};
