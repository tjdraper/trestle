#pragma once

#include "Protocol/SessionLink.h"
#include "Runners/RunnerLink.h"
#include "Session/SessionReference.h"

#include <QList>

#include <optional>

// The session a link names among this device's runners (spec §17), or none for a runner it hasn't
// paired with.
[[nodiscard]] std::optional<SessionReference> sessionLinkTarget(const SessionLink& link, const QList<RunnerLink*>& runners);
