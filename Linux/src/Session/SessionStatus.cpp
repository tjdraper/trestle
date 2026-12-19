#include "Session/SessionStatus.h"

#include "Protocol/Outcome.h"

#include <QCoreApplication>

namespace {

QString text(const char* source) {
    return QCoreApplication::translate("SessionStatus", source);
}

QString problemOf(const SessionSummary& summary) {
    if (summary.errorCode) {
        return *summary.errorCode == ErrorCode::loginRequired ? text("Needs Login") : text("Failed");
    }
    if (summary.stopReason == u"max_tokens") {
        return text("Token Limit");
    }
    return summary.stopReason == u"max_turn_requests" ? text("Turn Limit") : QString();
}

} // namespace

SessionStatus::SessionStatus(const SessionSummary& summary) {
    switch (summary.state) {
    case SessionState::Running:
        m_kind = Kind::Working;
        return;
    case SessionState::WaitingOnPerson:
        m_kind = Kind::NeedsYou;
        return;
    case SessionState::HeldByTerminal:
        m_kind = Kind::InTerminal;
        return;
    case SessionState::Idle:
    case SessionState::Closed:
    case SessionState::Unknown:
        break;
    }
    m_problem = problemOf(summary);
    if (!m_problem.isEmpty()) {
        m_kind = Kind::Problem;
    } else if (summary.unread) {
        m_kind = Kind::Unread;
    }
}

QString SessionStatus::title() const {
    switch (m_kind) {
    case Kind::Working:
        return text("Working");
    case Kind::NeedsYou:
        return text("Needs You");
    case Kind::InTerminal:
        return text("In Terminal");
    case Kind::Problem:
        return m_problem;
    case Kind::Unread:
        return text("Unread");
    case Kind::None:
        break;
    }
    return {};
}

QString SessionStatus::symbol() const {
    switch (m_kind) {
    case Kind::Working:
        return QStringLiteral("working");
    case Kind::NeedsYou:
        return QStringLiteral("hand");
    case Kind::InTerminal:
        return QStringLiteral("terminal");
    case Kind::Problem:
        return QStringLiteral("warning");
    case Kind::Unread:
        return QStringLiteral("dot");
    case Kind::None:
        break;
    }
    return {};
}
