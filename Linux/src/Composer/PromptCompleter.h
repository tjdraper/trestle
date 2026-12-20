#pragma once

#include "Composer/PromptCompletion.h"
#include "Composer/PromptDocument.h"
#include "Protocol/RunnerConnection.h"

#include <QCoro/QCoroTask>
#include <QObject>
#include <QSet>
#include <QTimer>
#include <QtQmlIntegration>

#include <functional>

// The list above the box while a slash command or an @-mention is typed: what it shows, which row is
// selected, and the files chosen from it, which send as links.
class PromptCompleter : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("A composer has one")

    // Empty while the list is closed.
    Q_PROPERTY(QList<CompletionItem> items READ items NOTIFY itemsChanged)
    Q_PROPERTY(int selected READ selected NOTIFY selectedChanged)

public:
    // Where files are searched for, or a null connection while there's nowhere.
    struct Place {
        RunnerConnection::Ptr connection;
        QString folder;
    };

    PromptCompleter(PromptDocument& prompt, std::function<Place()> place, QObject* parent = nullptr);

    [[nodiscard]] const QList<CompletionItem>& items() const { return m_items; }
    [[nodiscard]] int selected() const { return m_selected; }
    [[nodiscard]] const QSet<QString>& mentions() const { return m_mentions; }
    void setCommands(const QList<SessionCommand>& commands);
    // The prompt went out, so what was mentioned in it is done with.
    void sent();

    void moveSelection(int step);
    Q_INVOKABLE void complete(int index);
    // Stays closed for that command or mention.
    void dismiss();

signals:
    void itemsChanged();
    void selectedChanged();

private:
    void update();
    void show(const QList<CompletionItem>& items);
    QCoro::Task<> searchFiles();

    PromptDocument& m_prompt;
    std::function<Place()> m_place;
    QList<SessionCommand> m_commands;
    std::optional<CompletionTrigger> m_trigger;
    // Where the list was dismissed, or below 0.
    int m_dismissedAt = -1;
    QList<CompletionItem> m_items;
    int m_selected = 0;
    QSet<QString> m_mentions;
    // Each keystroke searches again, so it waits a moment first.
    QTimer m_search;
};
