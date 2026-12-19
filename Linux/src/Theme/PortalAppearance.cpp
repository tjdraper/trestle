#include "Theme/PortalAppearance.h"

#include <QDBusArgument>
#include <QDBusConnection>
#include <QDBusMessage>
#include <QDBusPendingCallWatcher>
#include <QDBusPendingReply>

namespace {

const QString service = QStringLiteral("org.freedesktop.portal.Desktop");
const QString path = QStringLiteral("/org/freedesktop/portal/desktop");
const QString interface = QStringLiteral("org.freedesktop.portal.Settings");
const QString appearance = QStringLiteral("org.freedesktop.appearance");
const QString colorSchemeKey = QStringLiteral("color-scheme");
const QString accentKey = QStringLiteral("accent-color");

// Read wraps its value in one more variant than ReadOne does.
QVariant unwrapped(QVariant value) {
    while (value.metaType() == QMetaType::fromType<QDBusVariant>()) {
        value = qvariant_cast<QDBusVariant>(value).variant();
    }
    return value;
}

} // namespace

PortalAppearance::PortalAppearance(QObject* parent) : QObject(parent) {
    QDBusConnection::sessionBus().connect(service, path, interface, QStringLiteral("SettingChanged"), this,
                                          SLOT(settingChanged(QString, QString, QDBusVariant)));
    read(colorSchemeKey);
    read(accentKey);
}

void PortalAppearance::read(const QString& key) {
    auto call = [key](const QString& method) {
        QDBusMessage message = QDBusMessage::createMethodCall(service, path, interface, method);
        message << appearance << key;
        return QDBusConnection::sessionBus().asyncCall(message);
    };
    // ReadOne is version 2 of the interface; older portals only have Read.
    auto* watcher = new QDBusPendingCallWatcher(call(QStringLiteral("ReadOne")), this);
    connect(watcher, &QDBusPendingCallWatcher::finished, this, [this, key, call](QDBusPendingCallWatcher* finished) {
        finished->deleteLater();
        const QDBusPendingReply<QDBusVariant> reply = *finished;
        if (!reply.isError()) {
            apply(key, reply.argumentAt(0));
            return;
        }
        if (reply.error().type() != QDBusError::UnknownMethod) {
            return;
        }
        auto* fallback = new QDBusPendingCallWatcher(call(QStringLiteral("Read")), this);
        connect(fallback, &QDBusPendingCallWatcher::finished, this, [this, key](QDBusPendingCallWatcher* done) {
            done->deleteLater();
            const QDBusPendingReply<QDBusVariant> reply = *done;
            if (!reply.isError()) {
                apply(key, reply.argumentAt(0));
            }
        });
    });
}

void PortalAppearance::settingChanged(const QString& group, const QString& key, const QDBusVariant& value) {
    if (group == appearance) {
        apply(key, value.variant());
    }
}

void PortalAppearance::apply(const QString& key, const QVariant& wrapped) {
    const QVariant value = unwrapped(wrapped);
    if (key == colorSchemeKey) {
        // 1 prefers dark, 2 prefers light, and anything else has no preference.
        const uint scheme = value.toUInt();
        std::optional<bool> prefersDark;
        if (scheme == 1 || scheme == 2) {
            prefersDark = scheme == 1;
        }
        if (prefersDark != m_prefersDark) {
            m_prefersDark = prefersDark;
            emit changed();
        }
    } else if (key == accentKey && value.canConvert<QDBusArgument>()) {
        const auto argument = value.value<QDBusArgument>();
        double red = -1;
        double green = -1;
        double blue = -1;
        argument.beginStructure();
        argument >> red >> green >> blue;
        argument.endStructure();
        // A component outside 0…1 means the desktop has no accent.
        const bool valid = red >= 0 && red <= 1 && green >= 0 && green <= 1 && blue >= 0 && blue <= 1;
        const std::optional<QColor> accent =
            valid ? std::optional(QColor::fromRgbF(static_cast<float>(red), static_cast<float>(green), static_cast<float>(blue)))
                  : std::nullopt;
        if (accent != m_accent) {
            m_accent = accent;
            emit changed();
        }
    }
}
