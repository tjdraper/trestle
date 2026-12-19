#pragma once

#include "Protocol/RunnerConnection.h"

#include <QString>

// How this device names itself to runners.
namespace ThisDevice {

[[nodiscard]] ClientHello hello();
[[nodiscard]] QString name();

// The runner's socket on this computer, in its data directory (§4 of the plan).
[[nodiscard]] QString localRunnerSocket();

} // namespace ThisDevice
