#pragma once

#include "CommandPalette/FuzzyMatcher.h"
#include "CommandPalette/SearchPickHistory.h"

#include <QDateTime>
#include <QList>
#include <QString>

// One row the command palette can offer: a menu command, an open tab, or a session to open.
struct CommandPaletteItem {
    // Stays the same when the title changes, such as Show Sidebar becoming Hide Sidebar, so the
    // palette's history still finds it.
    QString id;
    QString title;
    // The menu a command is in, or where a session runs.
    QString detail;
    // As the menu shows it, such as `Ctrl+Shift+R`.
    QString shortcut;
    // Every session on every runner would bury the commands, so sessions wait for a search.
    bool isListedBeforeTyping = true;

    bool operator==(const CommandPaletteItem&) const = default;
};

// The palette's items prepared for searching, built once per opening rather than on every
// keystroke.
class CommandPaletteSearch {
public:
    CommandPaletteSearch() = default;
    explicit CommandPaletteSearch(QList<CommandPaletteItem> items);

    [[nodiscard]] const QList<CommandPaletteItem>& items() const { return m_items; }

    // The positions in `items` to show, best first. With nothing typed, the items picked most
    // recently and often come first and the rest keep their order. Once something is typed, items
    // picked for that search before come first, then the best matches, and equal matches keep their
    // order.
    [[nodiscard]] QList<qsizetype> rank(const QString& query, const SearchPickHistory& history, const QDateTime& date) const;

private:
    QList<CommandPaletteItem> m_items;
    QList<FuzzyMatcher> m_matchers;
};
