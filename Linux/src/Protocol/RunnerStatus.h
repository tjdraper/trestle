#pragma once

#include <QDateTime>
#include <QJsonObject>
#include <QString>

#include <optional>

// What a runner says about itself, from `runner/status` and `runner/changed` (spec §6).
struct RunnerStatus {
    // How many pairing attempts failed in the last day, and when the latest did.
    struct PairingFailures {
        int count = 0;
        QDateTime latest;

        bool operator==(const PairingFailures&) const = default;
    };

    QString name;
    QString version;
    QString build;
    // `macOS` or `Linux`.
    QString os;
    std::optional<PairingFailures> pairingFailures;

    [[nodiscard]] static std::optional<RunnerStatus> read(const QJsonObject& json);
    [[nodiscard]] bool isMac() const { return os == u"macOS"; }

    bool operator==(const RunnerStatus&) const = default;
};
