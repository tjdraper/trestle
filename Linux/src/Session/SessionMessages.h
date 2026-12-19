#pragma once

#include "Protocol/RunnerNotification.h"

#include <QAbstractListModel>
#include <QList>
#include <QString>
#include <QtQmlIntegration>

// What a person and the agent said in a session, as plain text, until the transcript draws it (G3).
class SessionMessages : public QAbstractListModel {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("A session's follower has one")

public:
    enum Role : quint16 { TextRole = Qt::UserRole + 1, IsPersonRole };

    using QAbstractListModel::QAbstractListModel;

    [[nodiscard]] int rowCount(const QModelIndex& parent = {}) const override;
    [[nodiscard]] QVariant data(const QModelIndex& index, int role) const override;
    [[nodiscard]] QHash<int, QByteArray> roleNames() const override;

    // Throws away what it has, and shows nothing of what comes until `finishReplay`, since a long
    // session comes as thousands of events.
    void startReplay();
    void finishReplay();
    void apply(const RunnerNotification::SessionEvent& event);

    // The row of ACP's message ID, or -1.
    [[nodiscard]] int rowOf(const QString& messageId) const;

private:
    struct Message {
        QString messageId;
        bool isPerson = false;
        QString text;
    };

    QList<Message> m_messages;
    bool m_isReplaying = false;
    // Something other than a message came since the last one, so a chunk without an ID starts another.
    bool m_isInterrupted = false;
};
