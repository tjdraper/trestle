#include "Protocol/SessionFollowing.h"

#include <QJsonArray>

namespace {

QList<TranscriptEvent> readEvents(const QJsonArray& array) {
    QList<TranscriptEvent> events;
    events.reserve(array.size());
    for (const auto& value : array) {
        events.append(value.toObject());
    }
    return events;
}

} // namespace

OpenedSession OpenedSession::read(const QJsonObject& json) {
    const QJsonValue acp = json.value(u"acp");
    return {.session = SessionSummary::read(json.value(u"session").toObject()),
            .isFull = json.value(u"replay").toString() != u"resumed",
            .options = acp.isObject() ? std::optional(SessionOptions::read(acp.toObject())) : std::nullopt,
            .earlier = json.value(u"earlier").toString(),
            .standing = readEvents(json.value(u"standing").toArray())};
}

std::optional<SessionPiece> SessionPiece::read(const QJsonObject& json) {
    if (!json.value(u"events").isArray()) {
        return std::nullopt;
    }
    return SessionPiece{.events = readEvents(json.value(u"events").toArray()),
                        .earlier = json.value(u"earlier").toString(),
                        .reachesBefore = json.value(u"reachesBefore").toBool(true)};
}
