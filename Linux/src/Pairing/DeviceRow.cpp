#include "Pairing/DeviceRow.h"

#include <QCoreApplication>
#include <QLocale>

namespace {

constexpr qint64 minute = 60;
constexpr qint64 hour = 60 * minute;
constexpr qint64 day = 24 * hour;
constexpr qint64 warningDays = 14;

QString text(const char* source) {
    return QCoreApplication::translate("DeviceRow", source);
}

QString lastSeen(const QDateTime& then, const QDateTime& now) {
    const qint64 seconds = then.secsTo(now);
    if (seconds < minute) {
        return text("last seen just now");
    }
    if (seconds < 2 * minute) {
        return text("last seen a minute ago");
    }
    if (seconds < hour) {
        return text("last seen %1 minutes ago").arg(seconds / minute);
    }
    if (seconds < 2 * hour) {
        return text("last seen an hour ago");
    }
    if (seconds < day) {
        return text("last seen %1 hours ago").arg(seconds / hour);
    }
    if (seconds < 2 * day) {
        return text("last seen yesterday");
    }
    return text("last seen %1").arg(QLocale().toString(then.toLocalTime().date(), QLocale::ShortFormat));
}

QString kindName(const QString& kind) {
    if (kind == u"app") {
        return text("App");
    }
    if (kind == u"cli") {
        return text("Command line");
    }
    return kind == u"runner" ? text("Runner") : kind;
}

} // namespace

DeviceRow::DeviceRow(const Device& device, const QDateTime& now)
    : m_deviceId(device.deviceId), m_name(device.name), m_isCurrent(device.isCurrent) {
    const QString kind = kindName(device.kind);
    m_summary = device.platform.isEmpty() ? kind : text("%1 on %2").arg(kind, device.platform);
    if (device.lastSeenAt.isValid()) {
        m_summary = text("%1, %2").arg(m_summary, lastSeen(device.lastSeenAt, now));
    }
    if (!device.appExpiresAt.isValid()) {
        return;
    }
    const QString build = QStringLiteral("Trestle %1 (%2)").arg(device.appVersion, device.appBuild);
    if (device.appExpiresAt <= now) {
        m_hasExpired = true;
        m_expiryText = text("%1 has expired").arg(build);
        return;
    }
    m_expiresSoon = now.secsTo(device.appExpiresAt) <= warningDays * day;
    m_expiryText = text("%1 expires %2").arg(build, QLocale().toString(device.appExpiresAt.toLocalTime().date(), QLocale::ShortFormat));
}
