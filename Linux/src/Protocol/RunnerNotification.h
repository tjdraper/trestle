#pragma once

#include "Protocol/Line.h"
#include "Protocol/RunnerSettings.h"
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
    // ACP's `SessionUpdate`, exactly as the line sent it.
    QJsonObject update;
    // The subagent's ACP session ID, when the update belongs to one.
    QString subagent;
};

struct SessionCaughtUp {
    QString sessionId;
};

// The runner is sending a session again from the start, so what came before is thrown away.
struct SessionReset {
    QString sessionId;
};

struct SessionStateChanged {
    QString sessionId;
    bool deleted = false;
};

struct Other {
    QString method;
    QJsonObject params;
};

using Any = std::variant<Closing, LineChanged, SettingsChanged, LoginPrompt, LoginFinished, PairingCompleted, ProjectsChanged,
                         SessionsChanged, SessionEvent, SessionCaughtUp, SessionReset, SessionStateChanged, Other>;

// Other for a method the app doesn't decode, and for one whose parameters aren't what the spec says.
[[nodiscard]] Any read(const QString& method, const QJsonObject& params);

} // namespace RunnerNotification
