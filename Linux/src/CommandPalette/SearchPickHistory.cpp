#include "CommandPalette/SearchPickHistory.h"

#include "Shared/JsonFile.h"

#include <QJsonArray>

#include <algorithm>
#include <cmath>

namespace {

// About seven weeks after a single pick.
constexpr double forgottenWeight = 0.1;
constexpr qsizetype maxEntries = 1000;

} // namespace

double SearchPickHistory::Entry::weightAt(const QDateTime& date) const {
    const double elapsed = static_cast<double>(updated.msecsTo(date)) / 1000.0;
    return weight * std::pow(0.5, elapsed / static_cast<double>(halfLifeSeconds));
}

void SearchPickHistory::record(const QString& term, const QString& item, const QDateTime& date) {
    const auto found = std::ranges::find_if(m_entries, [&](const Entry& entry) { return entry.term == term && entry.item == item; });
    if (found != m_entries.end()) {
        found->weight = found->weightAt(date) + 1;
        found->updated = date;
    } else {
        m_entries.append({term, item, 1, date});
    }
    m_entries.removeIf([&](const Entry& entry) { return entry.weightAt(date) < forgottenWeight; });
    if (m_entries.size() > maxEntries) {
        std::ranges::stable_sort(m_entries, [&](const Entry& lhs, const Entry& rhs) { return lhs.weightAt(date) > rhs.weightAt(date); });
        m_entries.resize(maxEntries);
    }
}

QHash<QString, double> SearchPickHistory::boosts(const QString& term, const QDateTime& date) const {
    QHash<QString, double> boosts;
    if (term.isEmpty()) {
        return boosts;
    }
    for (const Entry& entry : m_entries) {
        if (entry.term.startsWith(term)) {
            const double typedShare = static_cast<double>(term.size()) / static_cast<double>(entry.term.size());
            boosts[entry.item] += entry.weightAt(date) * typedShare;
        }
    }
    return boosts;
}

QHash<QString, double> SearchPickHistory::weights(const QDateTime& date) const {
    QHash<QString, double> weights;
    for (const Entry& entry : m_entries) {
        weights[entry.item] += entry.weightAt(date);
    }
    return weights;
}

QJsonObject SearchPickHistory::toJson() const {
    QJsonArray entries;
    for (const Entry& entry : m_entries) {
        entries.append(QJsonObject{
            {QStringLiteral("term"), entry.term},
            {QStringLiteral("item"), entry.item},
            {QStringLiteral("weight"), entry.weight},
            {QStringLiteral("updated"), entry.updated.toUTC().toString(Qt::ISODateWithMs)},
        });
    }
    return {{QStringLiteral("entries"), entries}};
}

SearchPickHistory SearchPickHistory::fromJson(const QJsonObject& json) {
    SearchPickHistory history;
    const QJsonValue entries = json.value(QStringLiteral("entries"));
    if (!entries.isArray()) {
        return history;
    }
    for (const auto& value : entries.toArray()) {
        const QJsonObject entry = value.toObject();
        const QJsonValue term = entry.value(QStringLiteral("term"));
        const QJsonValue item = entry.value(QStringLiteral("item"));
        const QJsonValue weight = entry.value(QStringLiteral("weight"));
        const QDateTime updated = QDateTime::fromString(entry.value(QStringLiteral("updated")).toString(), Qt::ISODateWithMs);
        if (!term.isString() || !item.isString() || !weight.isDouble() || !updated.isValid()) {
            continue;
        }
        history.m_entries.append({term.toString(), item.toString(), weight.toDouble(), updated});
    }
    return history;
}

SearchPickHistory SearchPickHistory::read(const QString& path) {
    const std::optional<QJsonObject> json = JsonFile::read(path);
    return json ? fromJson(*json) : SearchPickHistory();
}

void SearchPickHistory::save(const QString& path) const {
    JsonFile::write(path, toJson());
}
