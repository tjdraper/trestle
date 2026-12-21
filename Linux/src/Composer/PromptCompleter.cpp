#include "Composer/PromptCompleter.h"

#include <QCoro/QCoroFuture>
#include <QPointer>
#include <QQmlEngine>

#include <algorithm>
#include <chrono>
#include <utility>

using namespace std::chrono_literals;

PromptCompleter::PromptCompleter(PromptDocument& prompt, std::function<Place()> place, QObject* parent)
    : QObject(parent), m_prompt(prompt), m_place(std::move(place)) {
    QQmlEngine::setObjectOwnership(this, QQmlEngine::CppOwnership);
    m_search.setSingleShot(true);
    m_search.setInterval(60ms);
    connect(&m_search, &QTimer::timeout, this, &PromptCompleter::searchFiles);
    connect(&m_prompt, &PromptDocument::textChanged, this, &PromptCompleter::update);
    connect(&m_prompt, &PromptDocument::caretChanged, this, &PromptCompleter::update);
}

void PromptCompleter::setCommands(const QList<SessionCommand>& commands) {
    if (commands != m_commands) {
        m_commands = commands;
        m_trigger.reset();
        update();
    }
}

void PromptCompleter::update() {
    const std::optional<CompletionTrigger> read = CompletionTrigger::read(m_prompt.document(), m_prompt.caret());
    if (!read) {
        m_dismissedAt = -1;
    }
    // Chosen rather than reset afterwards: GCC 16's optimizer warns that a reset trigger's fields are read.
    const std::optional<CompletionTrigger> trigger = read && read->start == m_dismissedAt ? std::nullopt : read;
    if (trigger == m_trigger) {
        return;
    }
    const bool wasMention = m_trigger && m_trigger->kind == CompletionTrigger::Kind::Mention;
    m_trigger = trigger;
    if (!trigger) {
        m_search.stop();
        show({});
    } else if (trigger->kind == CompletionTrigger::Kind::Command) {
        show(CompletionItem::commands(m_commands, trigger->query));
    } else {
        // The files found for the letters before stay until the new ones come, so the list doesn't blink.
        if (!wasMention) {
            show({});
        }
        m_search.start();
    }
}

void PromptCompleter::show(const QList<CompletionItem>& items) {
    if (m_selected != 0) {
        m_selected = 0;
        emit selectedChanged();
    }
    if (items != m_items) {
        m_items = items;
        emit itemsChanged();
    }
}

QCoro::Task<> PromptCompleter::searchFiles() {
    const QPointer<PromptCompleter> self = this;
    const std::optional<CompletionTrigger> searching = m_trigger;
    const Place place = m_place();
    if (!searching || !place.connection || place.folder.isEmpty()) {
        co_return;
    }
    const QJsonObject params{{QStringLiteral("path"), place.folder}, {QStringLiteral("query"), searching->query}};
    const RunnerConnection::Answer answer = co_await place.connection->call(QStringLiteral("files/search"), params);
    if (!self.isNull() && m_trigger == searching && answer.succeeded()) {
        show(CompletionItem::files(answer.value().value(u"files").toArray()));
    }
}

void PromptCompleter::moveSelection(int step) {
    const int count = static_cast<int>(m_items.size());
    if (count > 0) {
        m_selected = (m_selected + step + count) % count;
        emit selectedChanged();
    }
}

void PromptCompleter::complete(int index) {
    if (!m_trigger || index < 0 || index >= m_items.size()) {
        return;
    }
    const CompletionItem item = m_items.at(index);
    if (!item.path.isEmpty()) {
        m_mentions.insert(item.path);
        m_prompt.setMentions(m_mentions);
    }
    const CompletionTrigger trigger = *m_trigger;
    m_prompt.replace(trigger.start, trigger.length, item.replacement);
}

void PromptCompleter::dismiss() {
    if (m_trigger) {
        m_dismissedAt = m_trigger->start;
        update();
    }
}

void PromptCompleter::sent() {
    m_mentions.clear();
    m_prompt.setMentions({});
}
