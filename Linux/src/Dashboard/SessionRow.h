#pragma once

#include "Protocol/SessionSummary.h"
#include "Session/SessionItem.h"
#include "Session/SessionStatus.h"

#include <QDate>
#include <QObject>
#include <QString>
#include <QtQmlIntegration>

// A session as the dashboard's list draws it.
class SessionRow {
    Q_GADGET
    QML_VALUE_TYPE(sessionRow)

    Q_PROPERTY(QString title MEMBER title)
    Q_PROPERTY(QString location MEMBER location)
    Q_PROPERTY(QString time MEMBER time)
    Q_PROPERTY(QString snippet MEMBER snippet)
    Q_PROPERTY(bool isPinned MEMBER isPinned)
    Q_PROPERTY(SessionStatus status MEMBER status)

public:
    SessionRow() = default;
    SessionRow(const SessionItem& item, QDate today, const QList<SearchHit::Part>& parts = {});

    QString title;
    QString location;
    // Today's sessions show their time, and older ones the day, since the list is grouped by day.
    QString time;
    // The words a search matched, as Qt's StyledText with the matches bold, or empty.
    QString snippet;
    bool isPinned = false;
    SessionStatus status;

    // A session's own words never become markup.
    [[nodiscard]] static QString highlighted(const QList<SearchHit::Part>& parts);

    bool operator==(const SessionRow&) const = default;
};
