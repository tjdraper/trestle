#pragma once

#include "Protocol/SessionSummary.h"
#include "Runners/RunnerLink.h"
#include "Session/SessionReference.h"
#include "Session/SessionStatus.h"

#include <QList>
#include <QString>

// One session on one runner, as the app lists it.
struct SessionItem {
    RunnerLink::Ptr link;
    SessionSummary summary;

    [[nodiscard]] SessionReference reference() const { return {.runnerId = link->linkId(), .sessionId = summary.sessionId}; }
    [[nodiscard]] QString key() const { return reference().key(); }
    [[nodiscard]] SessionStatus status() const { return SessionStatus(summary); }
    [[nodiscard]] bool needsYou() const { return !summary.archived && status().needsYou(); }
    // Never empty.
    [[nodiscard]] QString title() const { return titleOf(summary); }
    // Its runner and project.
    [[nodiscard]] QString location() const;
    // How to continue the session in a terminal, as `trestle sessions` prints it, or empty for a line
    // other than Claude, whose picker never lists sessions Trestle starts (§6 of the plan).
    [[nodiscard]] QString resumeCommand() const;
    // Its link (spec §17), or empty before the runner's key is known.
    [[nodiscard]] QString sessionLink() const;

    // A harness titles a session from its first prompt, which can run to several lines.
    [[nodiscard]] static QString titleOf(const SessionSummary& summary);
    // Every session on these runners, newest first.
    [[nodiscard]] static QList<SessionItem> all(const QList<RunnerLink*>& links);
};
