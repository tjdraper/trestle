#include "NewSession/ChoiceList.h"

#include <algorithm>

void ChoiceList::setChoices(const QList<Choice>& choices) {
    if (choices == m_choices) {
        return;
    }
    m_choices = choices;
    update();
    if (!choosable().contains(m_highlighted)) {
        highlight({});
    }
    emit choicesChanged();
}

void ChoiceList::setSelected(const QString& key) {
    if (key != m_selected) {
        m_selected = key;
        emit selectedChanged();
    }
}

void ChoiceList::setQuery(const QString& query) {
    if (query == m_query) {
        return;
    }
    m_query = query;
    update();
    highlight(query.isEmpty() ? QString() : choosable().value(0));
    emit queryChanged();
}

void ChoiceList::update() {
    m_matches = Choice::matching(m_query, m_choices);
    QList<KeyedRows::Row> rows;
    for (const Choice& choice : std::as_const(m_matches)) {
        rows.append({.key = choice.key, .section = {}, .value = QVariant::fromValue(choice)});
    }
    m_rows.update(rows);
}

QStringList ChoiceList::choosable() const {
    QStringList keys;
    for (const Choice& choice : m_matches) {
        if (choice.isEnabled) {
            keys.append(choice.key);
        }
    }
    return keys;
}

void ChoiceList::highlight(const QString& key) {
    if (key != m_highlighted) {
        m_highlighted = key;
        emit highlightedChanged();
    }
}

void ChoiceList::move(int step) {
    const QStringList keys = choosable();
    if (keys.isEmpty()) {
        return;
    }
    const qsizetype last = keys.size() - 1;
    const qsizetype current = keys.indexOf(m_highlighted.isEmpty() ? m_selected : m_highlighted);
    const qsizetype first = step > 0 ? 0 : last;
    highlight(keys.at(current < 0 ? first : std::clamp<qsizetype>(current + step, 0, last)));
}

void ChoiceList::pick(const QString& key) {
    if (choosable().contains(key)) {
        emit picked(key);
        setQuery({});
        highlight({});
    }
}
