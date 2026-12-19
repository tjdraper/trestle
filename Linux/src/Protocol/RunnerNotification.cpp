#include "Protocol/RunnerNotification.h"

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
    return Other{method, params};
}

} // namespace RunnerNotification
