#include "Dashboard/DashboardFilters.h"

void DashboardFilters::setLineId(const QString& lineId) {
    if (lineId != m_lineId) {
        m_lineId = lineId;
        emit changed();
    }
}

void DashboardFilters::setStatus(Status status) {
    if (status != m_status) {
        m_status = status;
        emit changed();
    }
}

void DashboardFilters::setDays(Days days) {
    const DayRange range{.kind = static_cast<DayRange::Kind>(days)};
    // Chosen days come from `chooseDays`, with the days themselves.
    if (days != Days::ChosenDays && range != m_days) {
        m_days = range;
        emit changed();
    }
}

void DashboardFilters::chooseDays(QDate from, QDate through) {
    m_days = DayRange{.kind = DayRange::Kind::Days, .from = qMin(from, through), .through = qMax(from, through)};
    emit changed();
}

void DashboardFilters::clear() {
    m_lineId.clear();
    m_status = Status::AnyStatus;
    m_days = {};
    emit changed();
}

bool DashboardFilters::isFiltering() const {
    return !m_lineId.isEmpty() || m_status != Status::AnyStatus || m_days.kind != DayRange::Kind::Any;
}

bool DashboardFilters::passes(const SessionItem& item) const {
    if (!m_lineId.isEmpty() && item.summary.lineId != m_lineId) {
        return false;
    }
    if (const std::optional<DayRange::Interval> days = interval(); days && !days->contains(item.summary.updatedAt)) {
        return false;
    }
    const SessionStatus::Kind kind = item.status().kind();
    switch (m_status) {
    case Status::AnyStatus:
        return true;
    case Status::NeedsYou:
        return kind == SessionStatus::Kind::NeedsYou;
    case Status::Working:
        return kind == SessionStatus::Kind::Working;
    case Status::Unread:
        return kind == SessionStatus::Kind::Unread;
    case Status::InTerminal:
        return kind == SessionStatus::Kind::InTerminal;
    case Status::Problem:
        return kind == SessionStatus::Kind::Problem;
    }
    return true;
}
