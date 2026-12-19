#pragma once

#include "Protocol/SessionSummary.h"

#include <QObject>
#include <QString>
#include <QtQmlIntegration>

// The one status a session shows. Whether the runner holds the harness's process isn't one, since
// it's the runner's business.
class SessionStatus {
    Q_GADGET
    QML_VALUE_TYPE(sessionStatus)

    Q_PROPERTY(QString title READ title)
    Q_PROPERTY(QString symbol READ symbol)

public:
    enum class Kind : quint8 {
        None,
        Working,
        // A permission request or a form.
        NeedsYou,
        InTerminal,
        // A failed turn, a login, or a turn stopped by a limit. A turn a person cancelled isn't one.
        Problem,
        Unread,
    };

    SessionStatus() = default;
    explicit SessionStatus(const SessionSummary& summary);

    [[nodiscard]] Kind kind() const { return m_kind; }
    // In a word or two, or empty for a session with none.
    [[nodiscard]] QString title() const;
    // What `SessionStatusIcon` draws for it.
    [[nodiscard]] QString symbol() const;
    // Whether it belongs in Needs You: a request, a form, a problem, or unread messages.
    [[nodiscard]] bool needsYou() const { return m_kind == Kind::NeedsYou || m_kind == Kind::Problem || m_kind == Kind::Unread; }

    bool operator==(const SessionStatus&) const = default;

private:
    Kind m_kind = Kind::None;
    QString m_problem;
};
