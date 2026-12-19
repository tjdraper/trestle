#include "Protocol/Line.h"

#include <QHash>

namespace {

Line::State stateNamed(const QString& name) {
    static const QHash<QString, Line::State> states{
        {QStringLiteral("starting"), Line::State::Starting},
        {QStringLiteral("running"), Line::State::Running},
        {QStringLiteral("restarting"), Line::State::Restarting},
        {QStringLiteral("crashed"), Line::State::Crashed},
        {QStringLiteral("harnessMissing"), Line::State::HarnessMissing},
        {QStringLiteral("harnessTooOld"), Line::State::HarnessTooOld},
    };
    return states.value(name, Line::State::Unknown);
}

Line::Login loginNamed(const QString& name) {
    static const QHash<QString, Line::Login> logins{
        {QStringLiteral("authenticated"), Line::Login::Authenticated},
        {QStringLiteral("unauthenticated"), Line::Login::Unauthenticated},
        {QStringLiteral("not_required"), Line::Login::NotRequired},
    };
    return logins.value(name, Line::Login::Unknown);
}

LoginFinished::Result resultNamed(const QString& name) {
    if (name == u"succeeded") {
        return LoginFinished::Result::Succeeded;
    }
    return name == u"cancelled" ? LoginFinished::Result::Cancelled : LoginFinished::Result::Failed;
}

} // namespace

std::optional<Line> Line::read(const QJsonObject& json) {
    const QJsonObject harness = json.value(u"harness").toObject();
    Line line{
        .lineId = json.value(u"lineId").toString(),
        .name = json.value(u"name").toString(),
        .state = stateNamed(json.value(u"state").toString()),
        .harness = {.version = harness.value(u"version").toString(),
                    .minimum = harness.value(u"minimum").toString(),
                    .loginShell = harness.value(u"loginShell").toString(),
                    .loginShellFailed = harness.value(u"loginShellFailed").toBool(),
                    .latest = harness.value(u"latest").toString(),
                    .updatable = harness.value(u"updatable").toBool()},
        .login = loginNamed(json.value(u"login").toObject().value(u"state").toString()),
    };
    if (line.lineId.isEmpty() || line.name.isEmpty()) {
        return std::nullopt;
    }
    return line;
}

std::optional<LoginPrompt> LoginPrompt::read(const QJsonObject& json) {
    const LoginPrompt prompt{
        .loginId = json.value(u"loginId").toString(),
        .text = json.value(u"text").toString(),
        .url = json.value(u"url").toString(),
        .expectsInput = json.value(u"expectsInput").toBool(),
    };
    return prompt.loginId.isEmpty() ? std::nullopt : std::optional(prompt);
}

std::optional<LoginFinished> LoginFinished::read(const QJsonObject& json) {
    const LoginFinished finished{
        .loginId = json.value(u"loginId").toString(),
        .result = resultNamed(json.value(u"outcome").toString()),
        .message = json.value(u"error").toObject().value(u"message").toString(),
    };
    return finished.loginId.isEmpty() ? std::nullopt : std::optional(finished);
}
