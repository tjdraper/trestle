#include "Session/SessionMessages.h"

#include <algorithm>

int SessionMessages::rowCount(const QModelIndex& parent) const {
    return parent.isValid() || m_isReplaying ? 0 : static_cast<int>(m_messages.size());
}

QVariant SessionMessages::data(const QModelIndex& index, int role) const {
    if (!index.isValid() || index.row() >= rowCount()) {
        return {};
    }
    const Message& message = m_messages.at(index.row());
    switch (role) {
    case TextRole:
        return message.text;
    case IsPersonRole:
        return message.isPerson;
    default:
        return {};
    }
}

QHash<int, QByteArray> SessionMessages::roleNames() const {
    return {{TextRole, "text"}, {IsPersonRole, "isPerson"}};
}

void SessionMessages::startReplay() {
    beginResetModel();
    m_messages.clear();
    m_isReplaying = true;
    m_isInterrupted = false;
    endResetModel();
}

void SessionMessages::finishReplay() {
    if (m_isReplaying) {
        beginResetModel();
        m_isReplaying = false;
        endResetModel();
    }
}

void SessionMessages::apply(const RunnerNotification::SessionEvent& event) {
    if (!event.subagent.isEmpty()) {
        return;
    }
    const QString kind = event.update.value(u"sessionUpdate").toString();
    const bool isPerson = kind == u"user_message_chunk";
    if (!isPerson && kind != u"agent_message_chunk") {
        m_isInterrupted = true;
        return;
    }
    const QString text = event.update.value(u"content").toObject().value(u"text").toString();
    if (text.isEmpty()) {
        return;
    }
    const QString messageId = event.update.value(u"messageId").toString();
    const bool isInterrupted = std::exchange(m_isInterrupted, false);
    const int last = static_cast<int>(m_messages.size()) - 1;
    const bool continues = last >= 0 && m_messages.at(last).isPerson == isPerson && m_messages.at(last).messageId == messageId &&
                           !(messageId.isEmpty() && isInterrupted);
    if (continues) {
        m_messages[last].text += text;
        if (!m_isReplaying) {
            emit dataChanged(index(last), index(last), {TextRole});
        }
        return;
    }
    if (m_isReplaying) {
        m_messages.append({.messageId = messageId, .isPerson = isPerson, .text = text});
        return;
    }
    beginInsertRows({}, last + 1, last + 1);
    m_messages.append({.messageId = messageId, .isPerson = isPerson, .text = text});
    endInsertRows();
}

int SessionMessages::rowOf(const QString& messageId) const {
    if (messageId.isEmpty()) {
        return -1;
    }
    const auto found = std::ranges::find(m_messages, messageId, &Message::messageId);
    return found == m_messages.end() ? -1 : static_cast<int>(found - m_messages.begin());
}
