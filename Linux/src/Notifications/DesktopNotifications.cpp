#include "Notifications/DesktopNotifications.h"

#include <QCoro/QCoroDBusPendingCall>
#include <QDBusConnection>
#include <QDBusMessage>
#include <QDBusPendingCall>
#include <QDBusReply>
#include <QLoggingCategory>
#include <QPointer>
#include <QVariantMap>

#include <utility>

namespace {

Q_LOGGING_CATEGORY(lcNotifications, "trestle.notifications")

const QString service = QStringLiteral("org.freedesktop.Notifications");
const QString path = QStringLiteral("/org/freedesktop/Notifications");
const QString interface = QStringLiteral("org.freedesktop.Notifications");
const QString openAction = QStringLiteral("default");

QDBusMessage methodCall(const QString& method) {
    return QDBusMessage::createMethodCall(service, path, interface, method);
}

} // namespace

DesktopNotifications::DesktopNotifications(QObject* parent) : QObject(parent) {
    QDBusConnection bus = QDBusConnection::sessionBus();
    bus.connect(service, path, interface, QStringLiteral("ActionInvoked"), this, SLOT(actionInvoked(uint, QString)));
    bus.connect(service, path, interface, QStringLiteral("ActivationToken"), this, SLOT(activationToken(uint, QString)));
    bus.connect(service, path, interface, QStringLiteral("NotificationClosed"), this, SLOT(notificationClosed(uint, uint)));
}

void DesktopNotifications::show(const QString& key, const QString& title, const QString& body) {
    m_withdrawing.remove(key);
    ++m_posting[key];
    post(key, title, body);
}

QCoro::Task<> DesktopNotifications::post(QString key, QString title, QString body) {
    const QPointer<DesktopNotifications> self = this;
    // A service that takes markup in the body would draw an agent's markup, so it's escaped there.
    // The title is always plain text.
    const bool escapes = co_await takesMarkup();
    if (self.isNull()) {
        co_return;
    }
    if (m_withdrawing.contains(key)) {
        finishPosting(key);
        co_return;
    }
    QDBusMessage call = methodCall(QStringLiteral("Notify"));
    const QVariantMap hints{{QStringLiteral("desktop-entry"), QStringLiteral("trestle")},
                            {QStringLiteral("category"), QStringLiteral("im.received")}};
    call << QStringLiteral("Trestle") << m_ids.value(key, 0) << QStringLiteral("trestle") << title
         << (escapes ? body.toHtmlEscaped() : body) << QStringList{openAction, tr("Open")} << hints << -1;
    const QDBusReply<uint> reply = co_await QDBusConnection::sessionBus().asyncCall(call);
    if (self.isNull()) {
        co_return;
    }
    if (!reply.isValid()) {
        qCWarning(lcNotifications) << "The notification service refused a notification:" << reply.error().name();
    } else {
        m_ids.insert(key, reply.value());
        if (m_withdrawing.contains(key)) {
            close(m_ids.take(key));
        }
    }
    finishPosting(key);
}

void DesktopNotifications::finishPosting(const QString& key) {
    if (--m_posting[key] <= 0) {
        m_posting.remove(key);
        m_withdrawing.remove(key);
    }
}

QCoro::Task<bool> DesktopNotifications::takesMarkup() {
    if (!m_takesMarkup) {
        const QPointer<DesktopNotifications> self = this;
        const QDBusReply<QStringList> reply =
            co_await QDBusConnection::sessionBus().asyncCall(methodCall(QStringLiteral("GetCapabilities")));
        if (self.isNull()) {
            co_return true;
        }
        // Without an answer, escaping is the safe guess, though a service without markup then shows
        // its entities as typed.
        m_takesMarkup = !reply.isValid() || reply.value().contains(QStringLiteral("body-markup"));
    }
    co_return *m_takesMarkup;
}

void DesktopNotifications::withdraw(const QString& key) {
    if (m_posting.contains(key)) {
        m_withdrawing.insert(key);
    }
    if (const uint id = m_ids.take(key); id != 0) {
        close(id);
    }
}

void DesktopNotifications::close(uint id) {
    QDBusMessage call = methodCall(QStringLiteral("CloseNotification"));
    call << id;
    QDBusConnection::sessionBus().asyncCall(call);
}

void DesktopNotifications::activationToken(uint id, const QString& token) {
    m_tokens.insert(id, token);
}

void DesktopNotifications::actionInvoked(uint id, const QString& action) {
    const QString token = m_tokens.take(id);
    const QString key = m_ids.key(id);
    if (action != openAction || key.isEmpty()) {
        return;
    }
    qCInfo(lcNotifications) << "A person chose a notification";
    emit chosen(key, token);
}

void DesktopNotifications::notificationClosed(uint id, uint /*reason*/) {
    m_tokens.remove(id);
    // Keeps the key for one replaced since, whose ID is another.
    for (auto known = m_ids.begin(); known != m_ids.end(); ++known) {
        if (known.value() == id) {
            m_ids.erase(known);
            return;
        }
    }
}
