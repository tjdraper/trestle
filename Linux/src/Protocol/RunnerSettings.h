#pragma once

#include <QDateTime>
#include <QJsonObject>
#include <QString>
#include <QStringList>

#include <optional>

// A runner's settings, from `settings/get` and `settings/changed` (spec §6).
struct RunnerSettings {
    bool allowRunners = false;
    // Seconds.
    int closeIdleSessionsAfter = 600;
    // IP addresses, or `all` alone for every address the computer has.
    QStringList listenAddresses;
    int listenPort = 4485;
    // Whether the runner warns before a build of the app a paired device runs expires, or none from a
    // runner older than the warnings.
    std::optional<bool> buildExpiryWarnings;

    [[nodiscard]] static std::optional<RunnerSettings> read(const QJsonObject& json);
    // The parameters of the `settings/update` that changes `current` into these, holding only what
    // differs, or empty when nothing does. Turning `allowRunners` on says a person chose it (spec
    // §5), so only a person's choice in the app's own interface makes these.
    [[nodiscard]] QJsonObject updateFrom(const RunnerSettings& current) const;

    bool operator==(const RunnerSettings&) const = default;
};

// A device paired with a runner, from `devices/list` and `pairing/completed` (spec §12).
struct Device {
    QString deviceId;
    QString name;
    // `app`, `cli`, or `runner`.
    QString kind;
    QString platform;
    QDateTime lastSeenAt;
    // The device on this connection.
    bool isCurrent = false;

    // The build it last signed in with, and when that stops opening, when it does.
    QString appVersion;
    QString appBuild;
    QDateTime appExpiresAt;

    [[nodiscard]] static std::optional<Device> read(const QJsonObject& json);

    bool operator==(const Device&) const = default;
};
