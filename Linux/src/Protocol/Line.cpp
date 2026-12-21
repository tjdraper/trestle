#include "Protocol/Line.h"

#include "Protocol/JsonReading.h"

#include <QHash>
#include <QJsonArray>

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

// The Claude adapter says what kind of login each account is. Other harnesses don't.
bool readIsSubscription(const QJsonObject& login) {
    for (const auto& value : login.value(u"accounts").toArray()) {
        const QJsonObject account = value.toObject();
        if (account.value(u"active").toBool(true)) {
            return account.value(u"_meta").toObject().value(u"claudeCode").toObject().value(u"kind").toString() == u"account";
        }
    }
    return false;
}

} // namespace

std::optional<Line> Line::read(const QJsonObject& json) {
    const QJsonObject offered = json.value(u"offered").toObject();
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
        .quota = Quota::read(json.value(u"quota").toObject()),
        .login = loginNamed(json.value(u"login").toObject().value(u"state").toString()),
        .isSubscription = readIsSubscription(json.value(u"login").toObject()),
        .canSteer = json.value(u"capabilities").toObject().value(u"steer").toBool(),
        .oversight = Oversight::read(json.value(u"oversight").toObject()),
        .settingsCommands = JsonReading::strings(json.value(u"settingsCommands")),
        .offeredOptions = SessionOptions::read(offered.value(u"acp").toObject()),
        .offeredCommands = SessionCommand::readList(offered.value(u"commands")),
    };
    if (line.lineId.isEmpty() || line.name.isEmpty()) {
        return std::nullopt;
    }
    return line;
}

Line::Quota Line::Quota::read(const QJsonObject& json) {
    Quota quota;
    for (const auto& poolValue : json.value(u"pools").toArray()) {
        const QJsonObject pool = poolValue.toObject();
        Pool read{.poolId = pool.value(u"poolId").toString(),
                  .label = pool.value(u"label").toString(),
                  .state = pool.value(u"state").toString(),
                  .meters = {}};
        if (read.poolId.isEmpty()) {
            continue;
        }
        for (const auto& meterValue : pool.value(u"meters").toArray()) {
            const QJsonObject meter = meterValue.toObject();
            read.meters.append({.meterId = meter.value(u"meterId").toString(),
                                .label = meter.value(u"label").toString(),
                                .resetsAt = JsonReading::time(meter.value(u"resetsAt")),
                                .status = meter.value(u"status").toString()});
        }
        quota.pools.append(read);
    }
    return quota;
}

bool Line::needsPersonToSend(const QString& prompt) const {
    const QString trimmed = prompt.trimmed();
    if (!trimmed.startsWith(u'/')) {
        return false;
    }
    qsizetype end = 1;
    while (end < trimmed.size() && trimmed.at(end) != u' ' && trimmed.at(end) != u'\n') {
        ++end;
    }
    return settingsCommands.contains(trimmed.sliced(1, end - 1));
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
