#pragma once

#include "Protocol/RunnerSettings.h"

#include <QDateTime>
#include <QObject>
#include <QString>
#include <QtQmlIntegration>

// What a person is told about a device paired with a runner.
class DeviceRow {
    Q_GADGET
    QML_VALUE_TYPE(deviceRow)

    Q_PROPERTY(QString deviceId MEMBER m_deviceId)
    Q_PROPERTY(QString name MEMBER m_name)
    Q_PROPERTY(QString summary MEMBER m_summary)
    Q_PROPERTY(bool isCurrent MEMBER m_isCurrent)
    Q_PROPERTY(QString expiryText MEMBER m_expiryText)
    Q_PROPERTY(bool hasExpired READ hasExpired)
    Q_PROPERTY(bool expiresSoon READ expiresSoon)

public:
    DeviceRow() = default;
    DeviceRow(const Device& device, const QDateTime& now);

    [[nodiscard]] QString deviceId() const { return m_deviceId; }
    [[nodiscard]] QString summary() const { return m_summary; }
    [[nodiscard]] QString expiryText() const { return m_expiryText; }
    [[nodiscard]] bool hasExpired() const { return m_hasExpired; }
    // Within the two weeks the runner warns in.
    [[nodiscard]] bool expiresSoon() const { return m_expiresSoon; }

    bool operator==(const DeviceRow&) const = default;

private:
    QString m_deviceId;
    QString m_name;
    QString m_summary;
    bool m_isCurrent = false;
    QString m_expiryText;
    bool m_hasExpired = false;
    bool m_expiresSoon = false;
};
