#pragma once

#include "Protocol/SessionOptions.h"
#include "Protocol/SessionSummary.h"

#include <QJsonObject>
#include <QList>
#include <QString>

#include <optional>

// What opening and following a session answers and sends (spec §9).

// One of the session's notifications, as `{method, params}`, the way the runner sent it. The
// transcript draws these unchanged.
using TranscriptEvent = QJsonObject;

// The answer to `session/new` and `session/open`, and what `session/reset` carries. The session's
// content follows as notifications.
struct OpenedSession {
    std::optional<SessionSummary> session;
    // The content comes from the start, or from the part of the end asked for, rather than after what
    // the client has.
    bool isFull = true;
    // ACP's answer to opening the session, or none when it isn't open in its line.
    std::optional<SessionOptions> options;
    // The position of the first event sent, when more come before it, or empty.
    QString earlier;
    // What came before that and still holds, for the app's own interface and not the transcript, where
    // it comes again with its piece.
    QList<TranscriptEvent> standing;

    [[nodiscard]] static OpenedSession read(const QJsonObject& json);
};

// Some of a session from before what a client has, from `session/earlier` and `session/part`.
struct SessionPiece {
    // Oldest first.
    QList<TranscriptEvent> events;
    // The position of the first event when more come before it, or empty.
    QString earlier;
    // For `session/part`: nothing lies between the last event and the position asked before.
    bool reachesBefore = true;

    [[nodiscard]] static std::optional<SessionPiece> read(const QJsonObject& json);
};
