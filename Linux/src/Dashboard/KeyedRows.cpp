#include "Dashboard/KeyedRows.h"

#include <QSet>

#include <algorithm>

int KeyedRows::rowCount(const QModelIndex& parent) const {
    return parent.isValid() ? 0 : count();
}

QVariant KeyedRows::data(const QModelIndex& index, int role) const {
    if (!index.isValid() || index.row() >= count()) {
        return {};
    }
    const Row& row = m_rows.at(index.row());
    switch (role) {
    case KeyRole:
        return row.key;
    case SectionRole:
        return row.section;
    case ValueRole:
        return row.value;
    default:
        return {};
    }
}

QHash<int, QByteArray> KeyedRows::roleNames() const {
    return {{KeyRole, "key"}, {SectionRole, "section"}, {ValueRole, "value"}};
}

QStringList KeyedRows::keys() const {
    QStringList keys;
    keys.reserve(m_rows.size());
    for (const Row& row : m_rows) {
        keys.append(row.key);
    }
    return keys;
}

int KeyedRows::indexOf(const QString& key) const {
    const auto found = std::ranges::find(m_rows, key, &Row::key);
    return found == m_rows.end() ? -1 : static_cast<int>(found - m_rows.begin());
}

void KeyedRows::replace(const QList<Row>& rows) {
    beginResetModel();
    m_rows = rows;
    endResetModel();
    emit countChanged();
}

void KeyedRows::update(const QList<Row>& rows) {
    const qsizetype before = m_rows.size();
    QSet<QString> wanted;
    for (const Row& row : rows) {
        wanted.insert(row.key);
    }
    QSet<QString> kept;
    for (int index = count() - 1; index >= 0; --index) {
        if (wanted.contains(m_rows.at(index).key)) {
            kept.insert(m_rows.at(index).key);
            continue;
        }
        beginRemoveRows({}, index, index);
        m_rows.removeAt(index);
        endRemoveRows();
    }
    for (int index = 0; index < static_cast<int>(rows.size()); ++index) {
        const Row& row = rows.at(index);
        if (!kept.contains(row.key)) {
            beginInsertRows({}, index, index);
            m_rows.insert(index, row);
            endInsertRows();
            continue;
        }
        // Everything before `index` is in place, so a row that's kept is here or further down.
        if (const int from = indexOf(row.key); from != index) {
            beginMoveRows({}, from, from, {}, index);
            m_rows.move(from, index);
            endMoveRows();
        }
        if (m_rows.at(index) != row) {
            m_rows[index] = row;
            emit dataChanged(this->index(index), this->index(index));
        }
    }
    if (m_rows.size() != before) {
        emit countChanged();
    }
}
