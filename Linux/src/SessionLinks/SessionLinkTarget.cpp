#include "SessionLinks/SessionLinkTarget.h"

#include <algorithm>

std::optional<SessionReference> sessionLinkTarget(const SessionLink& link, const QList<RunnerLink*>& runners) {
    const auto found = std::ranges::find(runners, link.pin, &RunnerLink::pin);
    return found == runners.end() ? std::nullopt
                                  : std::optional(SessionReference{.runnerId = (*found)->linkId(), .sessionId = link.sessionId});
}
