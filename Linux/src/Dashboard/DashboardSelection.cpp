#include "Dashboard/DashboardSelection.h"

#include <QSet>

#include <algorithm>

void DashboardSelection::click(const QStringList& rows, const QString& key, bool extending, bool toggling) {
    if (extending) {
        extendTo(rows, key);
        return;
    }
    if (toggling) {
        if (!m_keys.removeOne(key)) {
            m_keys.append(key);
        }
    } else {
        m_keys = {key};
    }
    m_cursor = key;
    m_anchor = key;
}

void DashboardSelection::move(const QStringList& rows, qsizetype step, bool extending) {
    if (rows.isEmpty()) {
        return;
    }
    const qsizetype from = rows.indexOf(m_cursor);
    const qsizetype start = step > 0 ? 0 : rows.size() - 1;
    const qsizetype destination = from < 0 ? start : std::clamp<qsizetype>(from + step, 0, rows.size() - 1);
    click(rows, rows.at(destination), extending, false);
}

void DashboardSelection::extendTo(const QStringList& rows, const QString& key) {
    const qsizetype anchor = rows.indexOf(m_anchor);
    const qsizetype end = rows.indexOf(key);
    if (end < 0) {
        return;
    }
    if (anchor < 0) {
        m_anchor = key;
    }
    const qsizetype start = anchor < 0 ? end : anchor;
    m_keys = rows.mid(std::min(start, end), std::abs(end - start) + 1);
    m_cursor = key;
}

void DashboardSelection::selectAll(const QStringList& rows) {
    m_keys = rows;
    if (!rows.contains(m_cursor)) {
        m_cursor = rows.value(0);
        m_anchor = m_cursor;
    }
}

void DashboardSelection::clear() {
    *this = {};
}

void DashboardSelection::keepOnly(const QStringList& rows) {
    const QSet<QString> listed(rows.begin(), rows.end());
    m_keys.removeIf([&listed](const QString& key) { return !listed.contains(key); });
    if (!listed.contains(m_cursor)) {
        m_cursor.clear();
    }
    if (!listed.contains(m_anchor)) {
        m_anchor.clear();
    }
}
