#pragma once

#include <QString>

// A session a tab shows, by its runner and ID, and the message a search found in it.
struct SessionReference {
    QString runnerId;
    QString sessionId;
    QString messageId = {};

    // One tab per session, whichever message a search opened it at.
    [[nodiscard]] QString key() const { return runnerId + u'|' + sessionId; }

    bool operator==(const SessionReference&) const = default;
};
