#include "Protocol/RunnerNotification.h"

#include "Protocol/JsonReading.h"

#include <QJsonArray>

namespace {

using namespace RunnerNotification;

// A session's own notifications, which all name it.
std::optional<Any> readSession(const QString& method, const QJsonObject& params) {
    // `session/reset` names it in the summary it carries, as opening does.
    const QString named = params.value(u"sessionId").toString();
    const QString sessionId = named.isEmpty() ? params.value(u"session").toObject().value(u"sessionId").toString() : named;
    if (sessionId.isEmpty()) {
        return std::nullopt;
    }
    if (method == u"session/event") {
        return SessionEvent{.sessionId = sessionId,
                            .position = params.value(u"position").toString(),
                            .update = params.value(u"update").toObject(),
                            .subagent = params.value(u"subagent").toString()};
    }
    if (method == u"session/caughtUp") {
        return SessionCaughtUp{sessionId};
    }
    if (method == u"session/reset") {
        return SessionReset{sessionId};
    }
    if (method == u"session/state") {
        return SessionStateChanged{.sessionId = sessionId, .deleted = params.value(u"deleted").toBool()};
    }
    return std::nullopt;
}

SessionsChanged readSessionsChanged(const QJsonObject& params) {
    SessionsChanged changed{.changed = {}, .removed = JsonReading::strings(params.value(u"removed"))};
    for (const auto& value : params.value(u"changed").toArray()) {
        if (const std::optional<SessionSummary> summary = SessionSummary::read(value.toObject())) {
            changed.changed.append(*summary);
        }
    }
    return changed;
}

} // namespace

namespace RunnerNotification {

Any read(const QString& method, const QJsonObject& params) {
    if (method == u"connection/closing") {
        return Closing{params.value(u"reason").toString()};
    }
    if (method == u"line/changed") {
        if (const auto line = Line::read(params.value(u"line").toObject())) {
            return LineChanged{*line};
        }
    } else if (method == u"settings/changed") {
        if (const auto settings = RunnerSettings::read(params.value(u"settings").toObject())) {
            return SettingsChanged{*settings};
        }
    } else if (method == u"line/login/prompt") {
        if (const auto prompt = LoginPrompt::read(params)) {
            return *prompt;
        }
    } else if (method == u"line/login/finished") {
        if (const auto finished = LoginFinished::read(params)) {
            return *finished;
        }
    } else if (method == u"pairing/completed") {
        const auto device = Device::read(params.value(u"device").toObject());
        const QString pairingId = params.value(u"pairingId").toString();
        if (device && !pairingId.isEmpty()) {
            return PairingCompleted{pairingId, *device};
        }
    }
    if (method == u"projects/changed") {
        return ProjectsChanged{Project::readList(params)};
    }
    if (method == u"sessions/changed") {
        return readSessionsChanged(params);
    }
    if (const std::optional<Any> session = readSession(method, params)) {
        return *session;
    }
    return Other{method, params};
}

} // namespace RunnerNotification
