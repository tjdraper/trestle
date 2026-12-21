#include "Protocol/DeviceNotifications.h"

QJsonObject NotificationChoices::updateFrom(const NotificationChoices& current) const {
    QJsonObject changed;
    if (needsYou != current.needsYou) {
        changed.insert(u"needsYou", needsYou);
    }
    if (finished != current.finished) {
        changed.insert(u"finished", finished);
    }
    if (buildExpiry != current.buildExpiry) {
        changed.insert(u"buildExpiry", buildExpiry);
    }
    return changed;
}

std::optional<DeviceNotifications> DeviceNotifications::read(const QJsonObject& json) {
    const QJsonObject choices = json.value(u"notifications").toObject();
    const QJsonObject push = json.value(u"push").toObject();
    if (!choices.value(u"needsYou").isBool() || !choices.value(u"finished").isBool()) {
        return std::nullopt;
    }
    return DeviceNotifications{
        .choices = {.needsYou = choices.value(u"needsYou").toBool(),
                    .finished = choices.value(u"finished").toBool(),
                    .buildExpiry = choices.value(u"buildExpiry").toBool(true)},
        .pushKeyId = push.value(u"keyId").toString(),
        .isRegistered = push.value(u"registered").toBool(),
    };
}
