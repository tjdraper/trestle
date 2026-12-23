#pragma once

#include "Protocol/Line.h"
#include "Protocol/PersonRequests.h"
#include "Protocol/RunnerSettings.h"
#include "Protocol/RunnerStatus.h"
#include "Protocol/SessionFollowing.h"
#include "Protocol/SessionSummary.h"

#include <QJsonObject>
#include <QString>
#include <QStringList>

#include <variant>

// The messages a runner sends without being asked. The ones the app acts on are decoded; the rest
// stay as their method and parameters.
namespace RunnerNotification {

// Why the runner is closing the connection itself (spec §13).
struct Closing {
    QString reason;
};

struct LineChanged {
    Line line;
};

struct SettingsChanged {
    RunnerSettings settings;
};

// Sent whenever the failed pairing attempts change, carrying what `runner/status` would answer.
struct RunnerChanged {
    RunnerStatus runner;
};

struct PairingCompleted {
    QString pairingId;
    Device device;
};

// The runner's whole list, whenever any of it changes.
struct ProjectsChanged {
    QList<Project> projects;
};

struct SessionsChanged {
    QList<SessionSummary> changed;
    QStringList removed;
};

// One of ACP's session updates (spec §9).
struct SessionEvent {
    QString sessionId;
    QString position;
    // As the runner sent them, for the transcript: ACP's `SessionUpdate` is in `update`, and the
    // subagent's ACP session ID in `subagent` when the update belongs to one.
    QJsonObject params;
};

// A permission request or a form, with the parameters as the runner sent them for the transcript.
struct PersonAsked {
    QString sessionId;
    QString position;
    PersonRequest request;
    QJsonObject params;
};

struct PersonAnswered {
    QString sessionId;
    QString position;
    PersonRequest::Kind kind = PersonRequest::Kind::Permission;
    PersonAnswer answer;
    QJsonObject params;
};

// A form outside any session, such as an MCP server's login, which its line asks every interactive
// connection (spec §10).
struct LineFormAsked {
    QString lineId;
    PersonRequest request;

    // From the parameters of `form/requested`, which `lineForms/list` answers with too.
    [[nodiscard]] static std::optional<LineFormAsked> read(const QJsonObject& params);
};

// One answered here or elsewhere, or finished in the browser.
struct LineFormResolved {
    QString lineId;
    QString formId;
};

struct SessionCaughtUp {
    QString sessionId;
};

// The runner is sending a session again from the start, so what came before is thrown away.
struct SessionReset {
    QString sessionId;
    OpenedSession opened;
};

struct SessionStateChanged {
    QString sessionId;
    SessionState state = SessionState::Unknown;
    QDateTime turnStartedAt;
    QString stopReason;
    // The code the turn failed with, when one did.
    std::optional<int> errorCode;
    // While a terminal holds it: the terminal's turn has ended, so taking over may work.
    bool canTakeOver = false;
    // How many prompts wait for the turn to end.
    int queued = 0;
    QList<BackgroundWork> background;
    bool deleted = false;
};

struct Other {
    QString method;
    QJsonObject params;
};

using Any = std::variant<Closing, LineChanged, SettingsChanged, RunnerChanged, LoginPrompt, LoginFinished, PairingCompleted,
                         ProjectsChanged, SessionsChanged, SessionEvent, PersonAsked, PersonAnswered, LineFormAsked, LineFormResolved,
                         SessionCaughtUp, SessionReset, SessionStateChanged, Other>;

// Other for a method the app doesn't decode, and for one whose parameters aren't what the spec says.
[[nodiscard]] Any read(const QString& method, const QJsonObject& params);

} // namespace RunnerNotification
