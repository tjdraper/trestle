#pragma once

#include <QCoro/QCoroTask>
#include <QHash>
#include <QObject>
#include <QSet>
#include <QString>

#include <optional>

// The desktop's notifications, through the freedesktop notification service, which Omarchy shows with
// mako. Each is named by a key of the app's, and replaces the one showing under that key.
// https://specifications.freedesktop.org/notification-spec/latest/
class DesktopNotifications : public QObject {
    Q_OBJECT

public:
    explicit DesktopNotifications(QObject* parent = nullptr);

    // `title` and `body` are plain text, which may hold anything an agent wrote.
    void show(const QString& key, const QString& title, const QString& body);
    void withdraw(const QString& key);

signals:
    void chosen(const QString& key, const QString& activationToken);

private slots:
    void actionInvoked(uint id, const QString& action);
    void activationToken(uint id, const QString& token);
    void notificationClosed(uint id, uint reason);

private:
    QCoro::Task<> post(QString key, QString title, QString body);
    QCoro::Task<bool> takesMarkup();
    void finishPosting(const QString& key);
    static void close(uint id);

    // The service's ID for each key's notification while it shows.
    QHash<QString, uint> m_ids;
    // From the service's `ActivationToken`, which comes just before the action it's for.
    QHash<uint, QString> m_tokens;
    // Keys with a notification on its way to the service, and those withdrawn before it got there.
    QHash<QString, int> m_posting;
    QSet<QString> m_withdrawing;
    std::optional<bool> m_takesMarkup;
};
