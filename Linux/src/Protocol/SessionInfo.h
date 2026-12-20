#pragma once

#include "Protocol/SessionOptions.h"

#include <QJsonObject>
#include <QList>
#include <QString>

#include <optional>

// What the prompt box shows of a session: its modes and options, its slash commands, how full its
// context is, and the prompt the harness predicts next. It starts from the answer to opening the
// session, and each later event brings it up to date.
struct SessionInfo {
    SessionOptions options;
    QList<SessionCommand> commands;
    // None until the first `usage_update`.
    std::optional<ContextUsage> usage;
    // From ACP's unstable `prompt_suggestions_update`, or empty when the last turn predicted nothing.
    QString suggestion;

    // Applies one of the session's own updates, never a subagent's, which describes the subagent.
    // Answers whether it was one that says something here.
    bool apply(const QJsonObject& update);

    bool operator==(const SessionInfo&) const = default;
};
