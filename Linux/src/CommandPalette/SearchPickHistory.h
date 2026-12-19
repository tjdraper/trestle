#pragma once

#include <QDateTime>
#include <QHash>
#include <QJsonObject>
#include <QList>
#include <QString>

// Which items were picked from a search after typing which terms, so the one picked for a term
// comes first the next time it's typed. Each pick's weight halves every couple of weeks, so recent
// picks outrank old habits. Ported from Locus Launcher's launch history.
class SearchPickHistory {
public:
    struct Entry {
        QString term;
        QString item;
        double weight = 0;
        QDateTime updated;

        [[nodiscard]] double weightAt(const QDateTime& date) const;
        bool operator==(const Entry&) const = default;
    };

    static constexpr qint64 halfLifeSeconds = 14LL * 24 * 60 * 60;

    [[nodiscard]] const QList<Entry>& entries() const { return m_entries; }

    // Takes a term already passed through `FuzzyMatcher::foldedText`. A pick made with nothing typed
    // has an empty term, and counts only toward `weights`.
    void record(const QString& term, const QString& item, const QDateTime& date);

    // How much each item's past picks favor it for a term, keyed by the item, taking a term already
    // passed through `FuzzyMatcher::foldedText`. Picks after typing a longer term that starts with
    // this one count in proportion to how much of it has been typed, so an item picked for exactly
    // this term outranks one picked as often for a longer term.
    [[nodiscard]] QHash<QString, double> boosts(const QString& term, const QDateTime& date) const;

    // How recently and often each item has been picked, whatever was typed first.
    [[nodiscard]] QHash<QString, double> weights(const QDateTime& date) const;

    [[nodiscard]] QJsonObject toJson() const;
    // Empty when it can't be read.
    [[nodiscard]] static SearchPickHistory fromJson(const QJsonObject& json);
    // Empty when it isn't there or can't be read.
    [[nodiscard]] static SearchPickHistory read(const QString& path);
    void save(const QString& path) const;

    bool operator==(const SearchPickHistory&) const = default;

private:
    QList<Entry> m_entries;
};
