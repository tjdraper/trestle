#include "Runners/ThisDevice.h"

#include <QDir>
#include <QSysInfo>

namespace ThisDevice {

ClientHello hello() {
    return {.name = QStringLiteral("Trestle"), .version = QStringLiteral(TRESTLE_VERSION), .platform = QStringLiteral("Linux")};
}

QString name() {
    const QString host = QSysInfo::machineHostName();
    return host.isEmpty() ? QStringLiteral("Linux") : host;
}

QString localRunnerSocket() {
    // The runner ignores a relative XDG_STATE_HOME too, as the XDG specification says to.
    QString state = qEnvironmentVariable("XDG_STATE_HOME");
    if (!QDir::isAbsolutePath(state)) {
        state = QDir::homePath() + QStringLiteral("/.local/state");
    }
    return state + QStringLiteral("/trestle/runner.sock");
}

} // namespace ThisDevice
