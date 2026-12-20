#include "SessionLinks/LinkedSessionCards.h"

#include "Protocol/SessionLink.h"
#include "Session/SessionItem.h"

#include <algorithm>

namespace {

QString toneOf(const SessionStatus& status) {
    switch (status.kind()) {
    case SessionStatus::Kind::Working:
        return QStringLiteral("working");
    case SessionStatus::Kind::NeedsYou:
        return QStringLiteral("needsYou");
    case SessionStatus::Kind::Problem:
        return QStringLiteral("problem");
    case SessionStatus::Kind::Unread:
        return QStringLiteral("unread");
    case SessionStatus::Kind::InTerminal:
    case SessionStatus::Kind::None:
        break;
    }
    return QStringLiteral("idle");
}

QJsonObject message(const QString& url, const QString& title, const QString& status, const QString& tone) {
    return {{QStringLiteral("type"), QStringLiteral("sessionLink")},
            {QStringLiteral("url"), url},
            {QStringLiteral("title"), title},
            {QStringLiteral("status"), status},
            {QStringLiteral("tone"), tone}};
}

} // namespace

LinkedSessionCards::LinkedSessionCards(RunnersStore& runners, QObject* parent) : QObject(parent), m_runners(runners) {
    connect(&m_runners, &RunnersStore::linksChanged, this, &LinkedSessionCards::followRunners);
    followRunners();
}

void LinkedSessionCards::followRunners() {
    for (RunnerLink* link : m_runners.links()) {
        connect(link, &RunnerLink::statusChanged, this, &LinkedSessionCards::sendChanges, Qt::UniqueConnection);
        connect(&link->sessions(), &RunnerSessions::changed, this, &LinkedSessionCards::sendChanges, Qt::UniqueConnection);
    }
    sendChanges();
}

void LinkedSessionCards::watch(const QString& url) {
    m_sent.insert(url, {});
    sendChanges();
}

void LinkedSessionCards::sendChanges() {
    for (auto sent = m_sent.begin(); sent != m_sent.end(); ++sent) {
        const QJsonObject now = card(sent.key());
        if (now != sent.value()) {
            sent.value() = now;
            emit send(now);
        }
    }
}

QJsonObject LinkedSessionCards::card(const QString& url) const {
    const QString missing = QStringLiteral("missing");
    const std::optional<SessionLink> link = SessionLink::read(url);
    if (!link) {
        return message(url, tr("Session"), tr("Not a session link"), missing);
    }
    const QList<RunnerLink*> links = m_runners.links();
    const auto found = std::ranges::find(links, link->pin, &RunnerLink::pin);
    if (found == links.end()) {
        return message(url, tr("Session"), tr("On a runner this device hasn’t paired with"), missing);
    }
    RunnerLink* runner = *found;
    const std::optional<SessionSummary> summary = runner->sessions().session(link->sessionId);
    if (!summary) {
        return runner->isConnected() ? message(url, tr("Session"), tr("%1 · Not found").arg(runner->name()), missing)
                                     : message(url, tr("Session"), tr("%1 · Connecting…").arg(runner->name()), QStringLiteral("idle"));
    }
    const SessionStatus status(*summary);
    const QString words = status.title().isEmpty() ? tr("Idle") : status.title();
    return message(url, SessionItem::titleOf(*summary), runner->name() + QStringLiteral(" · ") + words, toneOf(status));
}
