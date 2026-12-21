#pragma once

#include <QJsonObject>
#include <QString>

#include <optional>

// Which notifications a device gets from a runner, which keeps the choice (spec §12).
struct NotificationChoices {
    // A permission request or a form.
    bool needsYou = true;
    // A turn that ended or failed.
    bool finished = true;
    // A build of the app about to expire. A runner older than the warnings doesn't say, and sends none.
    bool buildExpiry = true;

    // The parameters of the `notifications/update` that changes `current` into these, holding only
    // what differs, or empty when nothing does.
    [[nodiscard]] QJsonObject updateFrom(const NotificationChoices& current) const;

    bool operator==(const NotificationChoices&) const = default;
};

// This device's notifications from a runner, from `notifications/get` (spec §12).
struct DeviceNotifications {
    NotificationChoices choices;
    // The ID of the runner's key for Apple's push service, or empty without one.
    QString pushKeyId;
    // Whether this device has registered a push token.
    bool isRegistered = false;

    [[nodiscard]] static std::optional<DeviceNotifications> read(const QJsonObject& json);

    bool operator==(const DeviceNotifications&) const = default;
};
