#include "Protocol/RunnerSettings.h"

#include "Protocol/JsonReading.h"

#include <QJsonArray>

std::optional<RunnerSettings> RunnerSettings::read(const QJsonObject& json) {
    if (!json.value(u"allowRunners").isBool() || !json.value(u"closeIdleSessionsAfter").isDouble() ||
        !json.value(u"listenAddresses").isArray() || !json.value(u"listenPort").isDouble()) {
        return std::nullopt;
    }
    const QJsonValue warnings = json.value(u"buildExpiryWarnings");
    return RunnerSettings{
        .allowRunners = json.value(u"allowRunners").toBool(),
        .closeIdleSessionsAfter = json.value(u"closeIdleSessionsAfter").toInt(),
        .listenAddresses = JsonReading::strings(json.value(u"listenAddresses")),
        .listenPort = json.value(u"listenPort").toInt(),
        .buildExpiryWarnings = warnings.isBool() ? std::optional(warnings.toBool()) : std::nullopt,
    };
}

QJsonObject RunnerSettings::updateFrom(const RunnerSettings& current) const {
    QJsonObject changed;
    if (allowRunners != current.allowRunners) {
        changed.insert(u"allowRunners", allowRunners);
    }
    if (closeIdleSessionsAfter != current.closeIdleSessionsAfter) {
        changed.insert(u"closeIdleSessionsAfter", closeIdleSessionsAfter);
    }
    if (listenAddresses != current.listenAddresses) {
        changed.insert(u"listenAddresses", QJsonArray::fromStringList(listenAddresses));
    }
    if (listenPort != current.listenPort) {
        changed.insert(u"listenPort", listenPort);
    }
    if (buildExpiryWarnings && buildExpiryWarnings != current.buildExpiryWarnings) {
        changed.insert(u"buildExpiryWarnings", *buildExpiryWarnings);
    }
    if (changed.isEmpty()) {
        return {};
    }
    QJsonObject params{{QStringLiteral("settings"), changed}};
    if (allowRunners && !current.allowRunners) {
        params.insert(u"byPerson", true);
    }
    return params;
}

std::optional<Device> Device::read(const QJsonObject& json) {
    const QJsonObject app = json.value(u"app").toObject();
    const Device device{
        .deviceId = json.value(u"deviceId").toString(),
        .name = json.value(u"name").toString(),
        .kind = json.value(u"kind").toString(),
        .platform = json.value(u"platform").toString(),
        .lastSeenAt = JsonReading::time(json.value(u"lastSeenAt")),
        .isCurrent = json.value(u"current").toBool(),
        .appVersion = app.value(u"version").toString(),
        .appBuild = app.value(u"build").toString(),
        .appExpiresAt = JsonReading::time(app.value(u"expiresAt")),
    };
    return device.deviceId.isEmpty() ? std::nullopt : std::optional(device);
}
