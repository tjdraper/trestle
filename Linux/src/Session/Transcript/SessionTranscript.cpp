#include "Session/Transcript/SessionTranscript.h"

#include <algorithm>

SessionTranscript::Change SessionTranscript::prepend(const SessionPiece& piece, Place before) {
    if (before == Place::JumpedTo) {
        if (m_jumpedTo) {
            m_jumpedTo->events = piece.events + m_jumpedTo->events;
            m_jumpedTo->earlier = piece.earlier;
        }
    } else {
        m_newest.events = piece.events + m_newest.events;
        m_newest.earlier = piece.earlier;
        if (piece.earlier.isEmpty() && m_jumpedTo) {
            m_newest.events = m_jumpedTo->events + m_newest.events;
            m_newest.earlier = m_jumpedTo->earlier;
            m_jumpedTo.reset();
        }
    }
    return Earlier{.events = piece.events, .before = before, .more = !piece.earlier.isEmpty()};
}

SessionTranscript::Change SessionTranscript::jump(const SessionPiece& piece) {
    ++m_arrangement;
    if (piece.reachesBefore) {
        m_jumpedTo.reset();
        m_newest.events = piece.events + m_newest.events;
        m_newest.earlier = piece.earlier;
    } else {
        m_jumpedTo = Part{.events = piece.events, .earlier = piece.earlier};
    }
    return Jumped{.events = piece.events, .more = !piece.earlier.isEmpty(), .gap = !piece.reachesBefore};
}

void SessionTranscript::leaveJump() {
    if (m_jumpedTo) {
        ++m_arrangement;
        m_jumpedTo.reset();
    }
}

void SessionTranscript::startOver(const QString& earlier, const QString& openedTitle) {
    ++m_arrangement;
    m_openedTitle = openedTitle;
    m_newest = Part{.events = {}, .earlier = earlier};
    m_jumpedTo.reset();
}

bool SessionTranscript::reaches(const Target& target) const {
    if (m_newest.earlier.isEmpty()) {
        return true;
    }
    if (target.messageId.isEmpty()) {
        return m_jumpedTo && m_jumpedTo->earlier.isEmpty();
    }
    const auto holds = [&target](const Part& part) {
        return std::ranges::any_of(part.events, [&target](const TranscriptEvent& event) {
            return event.value(u"params").toObject().value(u"update").toObject().value(u"messageId").toString() == target.messageId;
        });
    };
    return holds(m_newest) || (m_jumpedTo && holds(*m_jumpedTo));
}

std::optional<SessionTranscript::Request> SessionTranscript::request(Place before) const {
    if (before == Place::JumpedTo) {
        return m_jumpedTo && !m_jumpedTo->earlier.isEmpty() ? std::optional(Request{.before = m_jumpedTo->earlier, .after = {}})
                                                            : std::nullopt;
    }
    if (m_newest.earlier.isEmpty()) {
        return std::nullopt;
    }
    Request request{.before = m_newest.earlier, .after = {}};
    if (m_jumpedTo && !m_jumpedTo->events.isEmpty()) {
        request.after = m_jumpedTo->events.constLast().value(u"params").toObject().value(u"position").toString();
    }
    return request;
}
