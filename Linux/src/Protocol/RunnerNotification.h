#pragma once

#include "Protocol/Line.h"
#include "Protocol/RunnerSettings.h"

#include <QJsonObject>
#include <QString>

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

struct Other {
    QString method;
    QJsonObject params;
};

using Any = std::variant<Closing, LineChanged, SettingsChanged, LoginPrompt, LoginFinished, PairingCompleted, Other>;

// Other for a method the app doesn't decode, and for one whose parameters aren't what the spec says.
[[nodiscard]] Any read(const QString& method, const QJsonObject& params);

} // namespace RunnerNotification
