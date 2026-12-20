#include "Tabs/WindowTabs.h"

#include <QQmlEngine>

#include <algorithm>
#include <utility>

WindowTabs::WindowTabs(QObject* parent) : QAbstractListModel(parent) {
    QQmlEngine::setObjectOwnership(this, QQmlEngine::CppOwnership);
}

int WindowTabs::rowCount(const QModelIndex& parent) const {
    return parent.isValid() ? 0 : count();
}

QVariant WindowTabs::data(const QModelIndex& index, int role) const {
    if (!index.isValid() || index.row() >= count() || role != TabRole) {
        return {};
    }
    return QVariant::fromValue(m_tabs.at(index.row()));
}

QHash<int, QByteArray> WindowTabs::roleNames() const {
    return {{TabRole, "tab"}};
}

void WindowTabs::setSize(QSize size) {
    if (size != m_size) {
        m_size = size;
        emit sizeChanged();
    }
}

void WindowTabs::setSessionWidth(const QString& width) {
    if (width != m_sessionWidth) {
        m_sessionWidth = width;
        emit sessionWidthChanged();
    }
}

void WindowTabs::insert(SessionTab* tab, int index) {
    const int position = std::clamp(index, 0, count());
    beginInsertRows({}, position, position);
    m_tabs.insert(position, tab);
    endInsertRows();
    emit countChanged();
    if (m_current == nullptr || !m_tabs.contains(m_current)) {
        m_current = tab;
    }
    // The selected tab's index moves when one is put before it.
    emit currentChanged();
}

void WindowTabs::remove(const SessionTab* tab) {
    const int index = indexOf(tab);
    if (index < 0) {
        return;
    }
    const bool wasCurrent = m_current == tab;
    beginRemoveRows({}, index, index);
    m_tabs.removeAt(index);
    endRemoveRows();
    emit countChanged();
    if (wasCurrent && !m_tabs.isEmpty()) {
        m_current = m_tabs.at(std::min(index, count() - 1));
    }
    emit currentChanged();
}

QList<SessionTab*> WindowTabs::takeAll() {
    beginResetModel();
    const QList<SessionTab*> tabs = std::exchange(m_tabs, {});
    endResetModel();
    return tabs;
}

void WindowTabs::move(const SessionTab* tab, int index) {
    const int from = indexOf(tab);
    const int destination = std::clamp(index, 0, count() - 1);
    if (from < 0 || from == destination) {
        return;
    }
    // Qt's model counts the destination before the row leaves, so moving right lands one further.
    beginMoveRows({}, from, from, {}, destination > from ? destination + 1 : destination);
    m_tabs.move(from, destination);
    endMoveRows();
    emit currentChanged();
}

void WindowTabs::select(int index) {
    if (index < 0 || index >= count() || m_tabs.at(index) == m_current) {
        return;
    }
    m_current = m_tabs.at(index);
    emit currentChanged();
}

void WindowTabs::selectNext() {
    if (count() > 1) {
        select((currentIndex() + 1) % count());
    }
}

void WindowTabs::selectPrevious() {
    if (count() > 1) {
        select((currentIndex() + count() - 1) % count());
    }
}
