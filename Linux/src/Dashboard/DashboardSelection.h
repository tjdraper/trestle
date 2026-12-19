#pragma once

#include <QString>
#include <QStringList>

// Which rows of the session list are selected, by their keys, as a file manager selects: a click
// takes one, Ctrl adds or takes away one, and Shift takes everything from the last one chosen.
class DashboardSelection {
public:
    [[nodiscard]] const QStringList& keys() const { return m_keys; }
    // The row the arrows move from, or empty.
    [[nodiscard]] QString cursor() const { return m_cursor; }

    void click(const QStringList& rows, const QString& key, bool extending, bool toggling);
    // Up or down by `step`, stopping at either end. The first or last row when none is the cursor.
    void move(const QStringList& rows, qsizetype step, bool extending);
    void selectAll(const QStringList& rows);
    void clear();
    // Forgets rows that aren't listed anymore, such as a session just archived, so no command acts on
    // a session nobody sees.
    void keepOnly(const QStringList& rows);

    bool operator==(const DashboardSelection&) const = default;

private:
    void extendTo(const QStringList& rows, const QString& key);

    QStringList m_keys;
    QString m_cursor;
    // Where Shift extends from.
    QString m_anchor;
};
