#pragma once

#include "NewSession/Choice.h"
#include "Shared/KeyedRows.h"

#include <QList>
#include <QObject>
#include <QString>
#include <QtQmlIntegration>

// A list with a search field: the choices the search leaves, and the one the arrows highlight while the
// field keeps the keyboard.
class ChoiceList : public QObject {
    Q_OBJECT
    QML_ELEMENT

    Q_PROPERTY(QList<Choice> choices READ choices WRITE setChoices NOTIFY choicesChanged)
    // The key of the one chosen, or empty.
    Q_PROPERTY(QString selected READ selected WRITE setSelected NOTIFY selectedChanged)
    Q_PROPERTY(QString query READ query WRITE setQuery NOTIFY queryChanged)
    Q_PROPERTY(QString highlighted READ highlighted NOTIFY highlightedChanged)
    // Each with a `choice` as its value.
    Q_PROPERTY(KeyedRows* rows READ rows CONSTANT)

public:
    using QObject::QObject;

    [[nodiscard]] QList<Choice> choices() const { return m_choices; }
    void setChoices(const QList<Choice>& choices);
    [[nodiscard]] QString selected() const { return m_selected; }
    void setSelected(const QString& key);
    [[nodiscard]] QString query() const { return m_query; }
    // Highlights the first match that can be chosen.
    void setQuery(const QString& query);
    [[nodiscard]] QString highlighted() const { return m_highlighted; }
    [[nodiscard]] KeyedRows* rows() { return &m_rows; }

    // Moves the highlight past what can't be chosen, and stops at either end.
    Q_INVOKABLE void move(int step);
    // Clears the search, which has done its work.
    Q_INVOKABLE void pick(const QString& key);

signals:
    void choicesChanged();
    void selectedChanged();
    void queryChanged();
    void highlightedChanged();
    void picked(const QString& key);

private:
    void update();
    void highlight(const QString& key);
    // The keys of the matches that can be chosen.
    [[nodiscard]] QStringList choosable() const;

    QList<Choice> m_choices;
    QList<Choice> m_matches;
    QString m_selected;
    QString m_query;
    QString m_highlighted;
    KeyedRows m_rows;
};
