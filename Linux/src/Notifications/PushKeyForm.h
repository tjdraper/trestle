#pragma once

#include "Runners/RunnerLink.h"

#include <QCoro/QCoroTask>
#include <QObject>
#include <QPointer>
#include <QString>
#include <QWindow>
#include <QtQmlIntegration>

#include <optional>

// A runner's key for Apple's push service, which it needs to notify iPhones and iPads, and whether it
// warns before their TestFlight builds expire (§12 of the plan). The app hands the key over and keeps
// none of it (§15).
class PushKeyForm : public QObject {
    Q_OBJECT
    QML_ELEMENT

    Q_PROPERTY(RunnerLink* link READ link WRITE setLink NOTIFY linkChanged REQUIRED)
    // The ID of the runner's key, or empty without one.
    Q_PROPERTY(QString keyId READ keyId NOTIFY changed)
    // A key was read from a file, and waits for its IDs.
    Q_PROPERTY(bool isNaming READ isNaming NOTIFY changed)
    // The key's ID as its file's name gave it, or empty.
    Q_PROPERTY(QString namedKeyId READ namedKeyId NOTIFY changed)
    // A runner older than the warnings has no setting for them.
    Q_PROPERTY(bool offersExpiryWarnings READ offersExpiryWarnings NOTIFY changed)
    Q_PROPERTY(bool warnsBeforeExpiry READ warnsBeforeExpiry NOTIFY changed)
    Q_PROPERTY(QString failure READ failure NOTIFY changed)

public:
    using QObject::QObject;

    Q_INVOKABLE void choose(QWindow* window);
    // Gives the runner the key read from the file chosen, with the IDs a person typed.
    Q_INVOKABLE void give(const QString& keyId, const QString& teamId);
    Q_INVOKABLE void cancel();
    Q_INVOKABLE void remove();
    Q_INVOKABLE void warnBeforeExpiry(bool warn);

    // Apple names the file `AuthKey_<key ID>.p8`. Empty for any other name.
    [[nodiscard]] static QString keyIdFromName(const QString& fileName);

    [[nodiscard]] RunnerLink* link() const { return m_link; }
    void setLink(RunnerLink* link);
    [[nodiscard]] QString keyId() const { return m_link.isNull() ? QString() : m_link->notifications()->pushKeyId(); }
    [[nodiscard]] bool isNaming() const { return m_key.has_value(); }
    [[nodiscard]] QString namedKeyId() const { return m_namedKeyId; }
    [[nodiscard]] bool offersExpiryWarnings() const;
    [[nodiscard]] bool warnsBeforeExpiry() const;
    [[nodiscard]] QString failure() const { return m_failure; }

signals:
    void linkChanged();
    void changed();

private:
    QCoro::Task<> read(QWindow* window);
    QCoro::Task<> act(std::function<QCoro::Task<std::optional<Failure>>()> action, bool forgetsKey);
    void setFailure(const QString& failure);

    QPointer<RunnerLink> m_link;
    // The text of the `.p8` file, held only until the runner has it.
    std::optional<QString> m_key;
    QString m_namedKeyId;
    QString m_failure;
};
