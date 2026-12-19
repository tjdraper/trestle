#pragma once

#include "Protocol/Outcome.h"

#include <QString>

// What to tell a person when something asked of a runner fails.
[[nodiscard]] QString describeFailure(const Failure& failure);
