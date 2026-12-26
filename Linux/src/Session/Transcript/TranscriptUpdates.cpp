#include "Session/Transcript/TranscriptUpdates.h"

#include <QJsonArray>
#include <QLoggingCategory>

#include <algorithm>
#include <chrono>
#include <utility>

using namespace std::chrono_literals;

namespace {

Q_LOGGING_CATEGORY(lcTranscript, "trestle.transcript")

constexpr qsizetype endFirstLimit = 300;
// Events per call into the page, so a long session never builds one enormous script.
constexpr qsizetype batchSize = 1000;

QJsonObject scrollTo(const SessionTranscript::Target& target) {
    if (target.messageId.isEmpty()) {
        return {{QStringLiteral("type"), QStringLiteral("scroll")}, {QStringLiteral("to"), QStringLiteral("top")}};
    }
    return {{QStringLiteral("type"), QStringLiteral("scrollTo")}, {QStringLiteral("messageId"), target.messageId}};
}

// Where the last turn starts, at its prompt, or a few hundred events from the end when the turn is
// longer than that.
qsizetype lastTurnStart(const QList<TranscriptEvent>& events) {
    const qsizetype earliest = std::max<qsizetype>(0, events.size() - endFirstLimit);
    const auto isPrompt = [&events](qsizetype index) {
        const QJsonObject update = events.at(index).value(u"params").toObject().value(u"update").toObject();
        return update.value(u"sessionUpdate").toString() == u"user_message_chunk";
    };
    qsizetype start = events.size() - 1;
    while (start >= earliest && !isPrompt(start)) {
        --start;
    }
    if (start < earliest) {
        return earliest;
    }
    while (start > earliest && isPrompt(start - 1)) {
        --start;
    }
    return start;
}

} // namespace

TranscriptUpdates::TranscriptUpdates(SessionFollower& follower, QObject* parent) : QObject(parent), m_follower(follower) {
    m_opening.start();
    m_flush.setSingleShot(true);
    // About a frame, so a burst of events crosses the bridge in one call.
    m_flush.setInterval(8ms);
    connect(&m_flush, &QTimer::timeout, this, &TranscriptUpdates::flush);
    m_paintWait.setSingleShot(true);
    m_paintWait.setInterval(2s);
    // The page says it painted from its next frame, which a hidden window may not draw, and what
    // arrives after would be held back for good.
    connect(&m_paintWait, &QTimer::timeout, this, [this] {
        qCInfo(lcTranscript) << "The transcript's page didn't say it painted, so the tab stops waiting";
        painted();
    });
    connect(&follower, &SessionFollower::transcriptChanged, this, &TranscriptUpdates::receive);
    connect(&follower, &SessionFollower::imageReceived, this, &TranscriptUpdates::sendImage);
}

void TranscriptUpdates::pageTaken() {
    m_opening.start();
}

void TranscriptUpdates::pageLoaded() {
    m_pageIsReady = true;
    m_needsWhole = true;
    flush();
}

void TranscriptUpdates::pageEnded() {
    m_pageIsReady = false;
    m_needsWhole = true;
    m_aboveEnd.reset();
    m_paintWait.stop();
    m_stage = Stage::Open;
    settle();
}

void TranscriptUpdates::painted() {
    if (m_stage != Stage::AwaitingPaint) {
        return;
    }
    m_stage = Stage::Open;
    m_paintWait.stop();
    qCInfo(lcTranscript) << "Opened a transcript of" << m_follower.transcript().newest().events.size() << "events in" << m_opening.elapsed()
                         << "ms";
    if (const auto above = std::exchange(m_aboveEnd, std::nullopt)) {
        sendEarlier(above->events, above->before, above->more);
    }
    flush();
    // Only now, so reading thousands of earlier events doesn't hold up drawing the last ones.
    m_follower.setHasPage();
}

void TranscriptUpdates::goTo(const SessionTranscript::Target& target) {
    m_target = target;
    settle();
    m_flush.start();
}

void TranscriptUpdates::cancelJump() {
    m_target.reset();
    SessionWants wants = m_follower.wants();
    wants.jump.reset();
    m_follower.setWants(wants);
    settle();
}

void TranscriptUpdates::loadingRowIsNear(SessionWants::LoadingRow row) {
    SessionWants wants = m_follower.wants();
    wants.loadingRow = row;
    m_follower.setWants(wants);
}

void TranscriptUpdates::imagesAreNear(const QStringList& imageIds) {
    SessionWants wants = m_follower.wants();
    wants.images = imageIds;
    // One sent a moment ago can still be in a list the page posted before it arrived.
    wants.images.removeIf([this](const QString& imageId) { return m_sentImages.contains(imageId); });
    m_follower.setWants(wants);
}

void TranscriptUpdates::receive(const SessionTranscript::Change& change) {
    if (std::holds_alternative<SessionTranscript::StartedOver>(change)) {
        // What the page shows stays until the session has arrived again.
        m_needsWhole = true;
        m_pending.clear();
        m_aboveEnd.reset();
    } else if (std::holds_alternative<SessionTranscript::JumpFailed>(change)) {
        m_target.reset();
    } else if (!std::holds_alternative<SessionTranscript::CaughtUp>(change) && !m_needsWhole) {
        m_pending.append(change);
    }
    if (!m_flush.isActive()) {
        m_flush.start();
    }
}

void TranscriptUpdates::settle() {
    const bool waits = m_needsWhole || m_target.has_value();
    if (waits != m_isWaiting) {
        m_isWaiting = waits;
        emit waitingChanged();
    }
}

void TranscriptUpdates::flush() {
    if (m_pageIsReady && m_needsWhole) {
        if (m_follower.isCaughtUp() && targetHasLoaded()) {
            drawWhole();
        }
    } else if (m_pageIsReady && m_stage != Stage::AwaitingPaint) {
        sendPending();
        if (const std::optional<SessionTranscript::Target> target = m_target; target && targetHasLoaded()) {
            m_target.reset();
            emit send(scrollTo(*target));
        }
    }
    settle();
}

bool TranscriptUpdates::targetHasLoaded() {
    if (!m_target || m_follower.transcript().reaches(*m_target)) {
        return true;
    }
    SessionWants wants = m_follower.wants();
    wants.jump = m_target;
    m_follower.setWants(wants);
    m_follower.setHasPage();
    return false;
}

void TranscriptUpdates::drawWhole() {
    m_needsWhole = false;
    m_pending.clear();
    m_sentImages.clear();
    m_follower.setWants({});
    if (!m_target) {
        m_follower.leaveJump();
    }
    const SessionTranscript::Part& newest = m_follower.transcript().newest();
    const bool drawsEndFirst = m_stage != Stage::Open && !m_target;
    const qsizetype start = drawsEndFirst ? lastTurnStart(newest.events) : 0;
    const bool hasEarlier = !newest.earlier.isEmpty();
    m_aboveEnd.reset();
    if (start > 0) {
        m_aboveEnd = SessionTranscript::Earlier{
            .events = newest.events.first(start), .before = SessionTranscript::Place::Newest, .more = hasEarlier};
    }
    emit send({{QStringLiteral("type"), QStringLiteral("clear")},
               {QStringLiteral("more"), start > 0 || hasEarlier},
               {QStringLiteral("title"), m_follower.transcript().openedTitle()},
               {QStringLiteral("hold"), true}});
    const std::optional<SessionTranscript::Part>& jumpedTo = m_follower.transcript().jumpedTo();
    sendEvents(QStringLiteral("events"), newest.events.sliced(start), {}, jumpedTo.has_value());
    if (jumpedTo) {
        sendJump(jumpedTo->events, !jumpedTo->earlier.isEmpty(), true);
    } else if (m_target) {
        emit send(scrollTo(*m_target));
    }
    m_target.reset();
    if (m_stage != Stage::Open) {
        m_stage = Stage::AwaitingPaint;
        emit send({{QStringLiteral("type"), QStringLiteral("caughtUp")}});
        m_paintWait.start();
    }
}

void TranscriptUpdates::sendPending() {
    QList<TranscriptEvent> appended;
    const auto sendAppended = [this, &appended] {
        if (!appended.isEmpty()) {
            sendEvents(QStringLiteral("events"), std::exchange(appended, {}));
        }
    };
    for (const SessionTranscript::Change& change : std::exchange(m_pending, {})) {
        if (const auto* event = std::get_if<SessionTranscript::Appended>(&change)) {
            appended.append(event->event);
        } else if (const auto* earlier = std::get_if<SessionTranscript::Earlier>(&change)) {
            sendAppended();
            sendEarlier(earlier->events, earlier->before, earlier->more);
        } else if (const auto* jumped = std::get_if<SessionTranscript::Jumped>(&change)) {
            sendAppended();
            sendJump(jumped->events, jumped->more, jumped->gap);
            m_target.reset();
        }
    }
    sendAppended();
}

void TranscriptUpdates::sendEarlier(const QList<TranscriptEvent>& events, SessionTranscript::Place before, bool more) {
    const QString place = before == SessionTranscript::Place::Newest ? QStringLiteral("newest") : QStringLiteral("jumpedTo");
    sendEvents(QStringLiteral("earlier"), events, {{QStringLiteral("before"), place}, {QStringLiteral("more"), more}});
}

void TranscriptUpdates::sendJump(const QList<TranscriptEvent>& events, bool more, bool gap) {
    QJsonObject fields{{QStringLiteral("more"), more}, {QStringLiteral("gap"), gap}};
    if (m_target && !m_target->messageId.isEmpty()) {
        fields.insert(u"messageId", m_target->messageId);
    }
    sendEvents(QStringLiteral("part"), events, fields);
}

void TranscriptUpdates::sendImage(const QString& imageId, const std::optional<QByteArray>& data) {
    m_sentImages.insert(imageId);
    QJsonObject message{{QStringLiteral("type"), QStringLiteral("sessionImageFailed")}, {QStringLiteral("imageId"), imageId}};
    if (data) {
        message.insert(u"type", QStringLiteral("sessionImage"));
        message.insert(u"data", QString::fromLatin1(data->toBase64()));
    }
    emit send(message);
}

void TranscriptUpdates::sendEvents(const QString& type, const QList<TranscriptEvent>& events, const QJsonObject& fields, bool holds) {
    qsizetype start = 0;
    do {
        const qsizetype end = std::min(start + batchSize, events.size());
        QJsonArray messages;
        for (qsizetype index = start; index < end; ++index) {
            messages.append(events.at(index));
        }
        QJsonObject message = fields;
        message.insert(u"type", type);
        message.insert(u"messages", messages);
        if (holds || end < events.size()) {
            message.insert(u"hold", true);
        }
        emit send(message);
        start = end;
    } while (start < events.size());
}
