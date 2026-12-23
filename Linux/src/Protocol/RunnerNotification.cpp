#include "Protocol/RunnerNotification.h"

#include "Protocol/JsonReading.h"

#include <QJsonArray>

namespace {

using namespace RunnerNotification;

std::optional<Any> readPersonRequest(const QString& method, const QString& sessionId, const QJsonObject& params) {
    const bool isForm = method.startsWith(u"form/");
    const PersonRequest::Kind kind = isForm ? PersonRequest::Kind::Form : PersonRequest::Kind::Permission;
    const QString requestId = params.value(isForm ? u"formId" : u"permissionId").toString();
    const QString position = params.value(u"position").toString();
    if (requestId.isEmpty()) {
        return std::nullopt;
    }
    if (method == u"permission/requested" || method == u"form/requested") {
        return PersonAsked{.sessionId = sessionId,
                           .position = position,
                           .request = {.kind = kind, .requestId = requestId, .request = params.value(u"request").toObject()},
                           .params = params};
    }
    if (method == u"permission/resolved" || method == u"form/resolved") {
        return PersonAnswered{.sessionId = sessionId,
                              .position = position,
                              .kind = kind,
                              .answer = {.requestId = requestId,
                                         .optionId = params.value(u"outcome").toObject().value(u"optionId").toString(),
                                         .answeredBy = params.value(u"answeredBy").toObject().value(u"name").toString()},
                              .params = params};
    }
    return std::nullopt;
}

std::optional<Any> readLineForm(const QString& method, const QJsonObject& params) {
    if (method == u"form/requested") {
        return LineFormAsked::read(params);
    }
    const QString lineId = params.value(u"lineId").toString();
    const QString formId = params.value(u"formId").toString();
    if (method == u"form/resolved" && !lineId.isEmpty() && !formId.isEmpty()) {
        return LineFormResolved{.lineId = lineId, .formId = formId};
    }
    return std::nullopt;
}

// A session's own notifications, which all name it.
std::optional<Any> readSession(const QString& method, const QJsonObject& params) {
    // `session/reset` names it in the summary it carries, as opening does.
    const QString named = params.value(u"sessionId").toString();
    const QString sessionId = named.isEmpty() ? params.value(u"session").toObject().value(u"sessionId").toString() : named;
    if (sessionId.isEmpty()) {
        return readLineForm(method, params);
    }
    if (method == u"session/event") {
        return SessionEvent{.sessionId = sessionId, .position = params.value(u"position").toString(), .params = params};
    }
    if (method == u"session/caughtUp") {
        return SessionCaughtUp{sessionId};
    }
    if (method == u"session/reset") {
        return SessionReset{.sessionId = sessionId, .opened = OpenedSession::read(params)};
    }
    if (method == u"session/state") {
        const QJsonValue error = params.value(u"error");
        return SessionStateChanged{.sessionId = sessionId,
                                   .state = readSessionState(params.value(u"state")),
                                   .turnStartedAt = JsonReading::time(params.value(u"turnStartedAt")),
                                   .stopReason = params.value(u"stopReason").toString(),
                                   .errorCode = error.isObject() ? std::optional(error.toObject().value(u"code").toInt()) : std::nullopt,
                                   .canTakeOver = params.value(u"canTakeOver").toBool(),
                                   .queued = params.value(u"queued").toInt(),
                                   .background = BackgroundWork::readList(params.value(u"background")),
                                   .deleted = params.value(u"deleted").toBool()};
    }
    return readPersonRequest(method, sessionId, params);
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

std::optional<LineFormAsked> LineFormAsked::read(const QJsonObject& params) {
    const QString lineId = params.value(u"lineId").toString();
    const QString formId = params.value(u"formId").toString();
    if (lineId.isEmpty() || formId.isEmpty()) {
        return std::nullopt;
    }
    return LineFormAsked{
        .lineId = lineId,
        .request = {.kind = PersonRequest::Kind::Form, .requestId = formId, .request = params.value(u"request").toObject()}};
}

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
    } else if (method == u"runner/changed") {
        if (const auto runner = RunnerStatus::read(params.value(u"runner").toObject())) {
            return RunnerChanged{*runner};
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
