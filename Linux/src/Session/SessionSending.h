#pragma once

#include "Composer/PromptAttachment.h"
#include "Protocol/SessionOptions.h"
#include "Session/SessionFollower.h"

#include <QCoro/QCoroTask>
#include <QJsonArray>
#include <QList>
#include <QPointer>

#include <optional>

// What a session's tab sends its runner: prompts, answers to what needs a person, and taking a session
// over from a terminal. Each says why it failed, or nothing once it's done.
namespace SessionSending {

using Sent = QCoro::Task<std::optional<Failure>>;

struct Prompt {
    QJsonArray content;
    // Uploaded first, and named before the text.
    QList<QPointer<PromptAttachment>> attachments;
    // Choices made before the session was open in its line, applied first.
    QList<OptionChange> changes;
    // A person sent it, and it starts with one of the line's settings commands (spec §5).
    bool byPerson = false;
    // The runner drops a prompt it has already had with this key, so sending it again after the
    // connection dropped can't send it twice (spec §9).
    QString key;
    // Ends the turn under way first.
    bool stopsTurn = false;
};

// Opens the session in its line first, when it was only followed.
[[nodiscard]] Sent prompt(QPointer<SessionFollower> follower, Prompt prompt);
// The session has to be open in its line.
[[nodiscard]] Sent change(QPointer<SessionFollower> follower, OptionChange change);
// Prompts queued behind the turn stay queued.
[[nodiscard]] Sent stopTurn(QPointer<SessionFollower> follower);
// The runner then sends the session again from the start.
[[nodiscard]] Sent takeOver(QPointer<SessionFollower> follower);

// Only for a choice a person made in the app's own interface (spec §5).
[[nodiscard]] Sent answerPermission(QPointer<SessionFollower> follower, QString permissionId, QString optionId);
// With ACP's `accept` and the form's content, or `decline`. Only for a choice a person made in the app's
// own interface (spec §5).
[[nodiscard]] Sent answerForm(QPointer<SessionFollower> follower, QString formId, QString action, QJsonObject content);
// Turns down what the session waited on when a person sent a prompt in its place: a form is declined, so
// the agent hears its questions were skipped, and a permission request is denied once. The prompt goes
// first, so the agent reads it as soon as it moves on. One answered meanwhile is left as it is.
[[nodiscard]] QCoro::Task<> setAside(QPointer<SessionFollower> follower, QList<PersonRequest> waiting);

} // namespace SessionSending
