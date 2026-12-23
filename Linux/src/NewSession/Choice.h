#pragma once

#include <QList>
#include <QObject>
#include <QString>
#include <QtQmlIntegration>

// One thing a new session's lists offer: a runner, an agent, or a folder.
class Choice {
    Q_GADGET
    QML_VALUE_TYPE(choice)

    Q_PROPERTY(QString key MEMBER key)
    Q_PROPERTY(QString title MEMBER title)
    Q_PROPERTY(QString detail MEMBER detail)
    Q_PROPERTY(QString symbol MEMBER symbol)
    Q_PROPERTY(bool isEnabled MEMBER isEnabled)

public:
    QString key;
    QString title;
    // Where a folder is, or why a runner or an agent can't be chosen.
    QString detail;
    QString symbol;
    bool isEnabled = true;

    // The choices with every word typed in their title or detail, in their own order.
    [[nodiscard]] static QList<Choice> matching(const QString& query, const QList<Choice>& choices);

    bool operator==(const Choice&) const = default;
};
