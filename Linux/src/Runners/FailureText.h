#pragma once

#include "Protocol/Outcome.h"

#include <QString>

// What to tell a person when something asked of a runner fails.
[[nodiscard]] QString describeFailure(const Failure& failure);
// The same for reading the file at `path`, which a missing file's message names, since an agent's
// relative path may not lead where the agent meant.
[[nodiscard]] QString describeFileFailure(const Failure& failure, const QString& path);
[[nodiscard]] QString describeMissingFile(const QString& path);
