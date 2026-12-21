#include "Protocol/RunnerStatus.h"

#include "Protocol/JsonReading.h"

std::optional<RunnerStatus> RunnerStatus::read(const QJsonObject& json) {
    RunnerStatus status{.name = json.value(u"name").toString(),
                        .version = json.value(u"version").toString(),
                        .build = json.value(u"build").toString(),
                        .os = json.value(u"os").toString(),
                        .pairingFailures = std::nullopt};
    if (status.name.isEmpty()) {
        return std::nullopt;
    }
    const QJsonObject failures = json.value(u"pairingFailures").toObject();
    const QDateTime latest = JsonReading::time(failures.value(u"latest"));
    if (failures.value(u"count").toInt() > 0 && latest.isValid()) {
        status.pairingFailures = PairingFailures{.count = failures.value(u"count").toInt(), .latest = latest};
    }
    return status;
}
