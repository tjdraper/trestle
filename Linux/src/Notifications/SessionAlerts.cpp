#include "Notifications/SessionAlerts.h"

#include "Session/SessionItem.h"

#include <QLoggingCategory>
#include <QPointer>

#include <utility>

namespace {

Q_LOGGING_CATEGORY(lcAlerts, "trestle.alerts")

} // namespace

SessionAlerts::SessionAlerts(RunnersStore& runners, IsRead isRead, QObject* parent)
    : QObject(parent), m_runners(runners), m_isRead(std::move(isRead)) {}

void SessionAlerts::start() {
    connect(&m_runners, &RunnersStore::linksChanged, this, &SessionAlerts::watch);
    watch();
}

void SessionAlerts::watch() {
    for (RunnerLink* link : m_runners.links()) {
        if (m_watched.contains(link)) {
            continue;
        }
        m_watched.insert(link);
        connect(link, &QObject::destroyed, this, [this, link] { m_watched.remove(link); });
        connect(&link->sessions(), &RunnerSessions::changed, this, &SessionAlerts::apply);
        connect(link, &RunnerLink::statusChanged, this, &SessionAlerts::apply);
        connect(link->lineForms(), &LineForms::asked, this,
                [this, link](const QString& formId, const QString& lineName) {
                    m_waitingForms.insert(formKey(link->linkId(), formId));
                    notifyAboutForm(link->shared_from_this(), formId, lineName);
                });
        connect(link->lineForms(), &LineForms::settled, this,
                [this, link](const QString& formId) {
                    m_waitingForms.remove(formKey(link->linkId(), formId));
                    withdraw(formKey(link->linkId(), formId));
                });
    }
    apply();
}

void SessionAlerts::apply() {
    QHash<QString, QHash<QString, Snapshot>> known;
    for (RunnerLink* link : m_runners.links()) {
        if (!link->isConnected()) {
            continue;
        }
        QHash<QString, Snapshot>& sessions = known[link->linkId()];
        for (const SessionSummary& summary : link->sessions().byId()) {
            sessions.insert(
                summary.sessionId,
                Snapshot{.title = SessionItem::titleOf(summary), .status = SessionStatus(summary), .isArchived = summary.archived});
        }
        const auto before = m_known.constFind(link->linkId());
        if (before == m_known.cend()) {
            continue;
        }
        const NotificationChoices choices = link->notifications()->choices();
        for (auto session = sessions.cbegin(); session != sessions.cend(); ++session) {
            const auto old = before->constFind(session.key());
            if (old == before->cend() || old->status == session->status) {
                continue;
            }
            const SessionReference reference{.runnerId = link->linkId(), .sessionId = session.key()};
            if (!session->needsYou()) {
                withdraw(reference.key());
            }
            const QString news = SessionAlerts::news(old->status, session->status, choices);
            if (news.isEmpty() || m_isRead(reference)) {
                continue;
            }
            notifyAboutSession(link->shared_from_this(), session.key(), *session, news);
        }
    }
    m_known = std::move(known);
}

// What a change of status is worth a notification for: a request or a form, or a turn that ended. A
// turn that ended while someone read it, on any device, isn't unread, so it isn't news.
QString SessionAlerts::news(const SessionStatus& old, const SessionStatus& now, const NotificationChoices& choices) {
    using Kind = SessionStatus::Kind;
    if (now.kind() == Kind::NeedsYou) {
        return choices.needsYou ? tr("Needs you") : QString();
    }
    const bool wasTurn = old.kind() == Kind::Working || old.kind() == Kind::NeedsYou;
    if (!wasTurn || !choices.finished) {
        return {};
    }
    if (now.kind() == Kind::Unread) {
        return tr("Finished");
    }
    return now.kind() == Kind::Problem ? now.title() : QString();
}

QCoro::Task<> SessionAlerts::notifyAboutSession(RunnerLink::Ptr link, QString sessionId, Snapshot session, QString news) {
    const QPointer<SessionAlerts> self = this;
    const bool needsYou = session.status.kind() == SessionStatus::Kind::NeedsYou;
    const bool shows = co_await link->shouldShowAlert(needsYou, sessionId);
    if (self.isNull() || !shows) {
        co_return;
    }
    const QHash<QString, Snapshot> sessions = m_known.value(link->linkId());
    const auto now = sessions.constFind(sessionId);
    if (now == sessions.cend() || now->status != session.status) {
        co_return;
    }
    const SessionReference reference{.runnerId = link->linkId(), .sessionId = sessionId};
    show(reference.key(), reference, session.title, tr("%1 · %2").arg(news, link->name()));
    qCInfo(lcAlerts) << "Notified about a session:" << (needsYou ? "needs you" : "turn ended");
}

QCoro::Task<> SessionAlerts::notifyAboutForm(RunnerLink::Ptr link, QString formId, QString lineName) {
    if (!link->notifications()->choices().needsYou) {
        co_return;
    }
    const QPointer<SessionAlerts> self = this;
    const bool shows = co_await link->shouldShowAlert(true, {});
    if (self.isNull() || !shows || !m_waitingForms.contains(formKey(link->linkId(), formId))) {
        co_return;
    }
    show(formKey(link->linkId(), formId), FormTarget{link->linkId()}, lineName, tr("Needs you · %1").arg(link->name()));
    qCInfo(lcAlerts) << "Notified about a form outside any session";
}

QString SessionAlerts::formKey(const QString& runnerId, const QString& formId) {
    return QStringLiteral("form|") + runnerId + u'|' + formId;
}

void SessionAlerts::show(const QString& key, const Target& target, const QString& title, const QString& body) {
    m_targets.insert(key, target);
    emit shown(key, title, body);
}

void SessionAlerts::withdraw(const QString& key) {
    if (m_targets.remove(key) > 0) {
        emit withdrawn(key);
    }
}

void SessionAlerts::choose(const QString& key, const QString& activationToken) {
    const auto target = m_targets.constFind(key);
    if (target == m_targets.cend()) {
        return;
    }
    if (const auto* reference = std::get_if<SessionReference>(&*target)) {
        emit sessionChosen(*reference, activationToken);
    } else {
        emit formChosen(std::get<FormTarget>(*target).runnerId, activationToken);
    }
}
