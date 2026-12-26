#pragma once

#include "Protocol/SessionFollowing.h"

#include <QList>
#include <QString>
#include <QStringList>

#include <optional>
#include <variant>

// What this device has of a session's content: its newest part, which grows at the end as the session
// goes on and at the start as earlier pieces load, and at most one part further back that a person
// jumped to.
class SessionTranscript {
public:
    struct Part {
        QList<TranscriptEvent> events;
        // Where to ask for the events before it, or empty when it starts the session.
        QString earlier;
    };

    enum class Place : quint8 { Newest, JumpedTo };

    // A message to show, by ACP's ID, or the session's start when that's empty.
    struct Target {
        QString messageId;

        bool operator==(const Target&) const = default;
    };

    // What the page has to do to show the same.
    struct StartedOver {};
    struct CaughtUp {};
    struct Appended {
        TranscriptEvent event;
    };
    struct Earlier {
        QList<TranscriptEvent> events;
        Place before = Place::Newest;
        // Something is still missing before the events.
        bool more = false;
    };
    struct Jumped {
        QList<TranscriptEvent> events;
        bool more = false;
        // Something is missing between the events and the newest part.
        bool gap = false;
    };
    struct JumpFailed {};
    using Change = std::variant<StartedOver, CaughtUp, Appended, Earlier, Jumped, JumpFailed>;

    // What to ask the runner for to have what's before a place.
    struct Request {
        QString before;
        // The gap above the newest part ends here, or empty.
        QString after;
    };

    SessionTranscript() = default;
    explicit SessionTranscript(const QString& earlier) { m_newest.earlier = earlier; }

    [[nodiscard]] const Part& newest() const { return m_newest; }
    [[nodiscard]] const std::optional<Part>& jumpedTo() const { return m_jumpedTo; }
    // Goes up when an answer asked for before no longer fits.
    [[nodiscard]] int arrangement() const { return m_arrangement; }

    void append(const TranscriptEvent& event) { m_newest.events.append(event); }
    [[nodiscard]] Change prepend(const SessionPiece& piece, Place before);
    // Takes a part from further back in place of any jumped to before.
    [[nodiscard]] Change jump(const SessionPiece& piece);
    void leaveJump();
    // Throws everything away, for the session sent again from `earlier`.
    void startOver(const QString& earlier, const QString& openedTitle);

    // The session's title when it was opened, so the harness sending it again isn't news.
    [[nodiscard]] const QString& openedTitle() const { return m_openedTitle; }

    // Whether the target has loaded, or never will since everything has.
    [[nodiscard]] bool reaches(const Target& target) const;
    [[nodiscard]] std::optional<Request> request(Place before) const;

private:
    Part m_newest;
    std::optional<Part> m_jumpedTo;
    int m_arrangement = 0;
    QString m_openedTitle;
};

// What the transcript needs next from the runner, the most urgent first.
struct SessionWants {
    enum class LoadingRow : quint8 { None, Top, Gap };

    // Where a person jumped to that hasn't loaded.
    std::optional<SessionTranscript::Target> jump;
    // The loading row near the screen.
    LoadingRow loadingRow = LoadingRow::None;
    // The images about to show, the nearest first.
    QStringList images;

    bool operator==(const SessionWants&) const = default;
};
