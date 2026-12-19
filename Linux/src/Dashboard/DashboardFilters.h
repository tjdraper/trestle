#pragma once

#include "Dashboard/DayRange.h"
#include "Session/SessionItem.h"

#include <QObject>
#include <QString>
#include <QtQmlIntegration>

// What the dashboard's toolbar narrows the sessions by: their line, status, and days. Runner and
// project are the sidebar's.
class DashboardFilters : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("The dashboard has one")

    Q_PROPERTY(QString lineId READ lineId WRITE setLineId NOTIFY changed)
    Q_PROPERTY(DashboardFilters::Status status READ status WRITE setStatus NOTIFY changed)
    Q_PROPERTY(DashboardFilters::Days days READ days WRITE setDays NOTIFY changed)
    Q_PROPERTY(QString daysTitle READ daysTitle NOTIFY changed)
    Q_PROPERTY(bool isFiltering READ isFiltering NOTIFY changed)

public:
    enum class Status : quint8 { AnyStatus, NeedsYou, Working, Unread, InTerminal, Problem };
    Q_ENUM(Status)
    // In DayRange::Kind's order.
    enum class Days : quint8 { AnyDay, Today, Yesterday, LastWeek, LastMonth, ChosenDays };
    Q_ENUM(Days)

    using QObject::QObject;

    [[nodiscard]] QString lineId() const { return m_lineId; }
    void setLineId(const QString& lineId);
    [[nodiscard]] Status status() const { return m_status; }
    void setStatus(Status status);
    [[nodiscard]] Days days() const { return static_cast<Days>(m_days.kind); }
    void setDays(Days days);
    Q_INVOKABLE void chooseDays(QDate from, QDate through);
    Q_INVOKABLE void clear();

    [[nodiscard]] QString daysTitle() const { return m_days.title(); }
    [[nodiscard]] bool isFiltering() const;
    [[nodiscard]] std::optional<DayRange::Interval> interval() const { return m_days.interval(QDate::currentDate()); }
    [[nodiscard]] bool passes(const SessionItem& item) const;

signals:
    void changed();

private:
    QString m_lineId;
    Status m_status = Status::AnyStatus;
    DayRange m_days;
};
