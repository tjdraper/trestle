#include "Tabs/SessionTab.h"

#include <QQmlEngine>
#include <QUuid>

#include <utility>

const QString SessionTab::dashboardKey = QStringLiteral("dashboard");

SessionTab::SessionTab(QObject* parent) : QObject(parent), m_key(dashboardKey) {
    QQmlEngine::setObjectOwnership(this, QQmlEngine::CppOwnership);
}

SessionTab::SessionTab(const SessionContext& context, const SessionReference& reference, QObject* parent)
    : QObject(parent), m_composer(new Composer(context.downloads, context.quickLook, this)) {
    QQmlEngine::setObjectOwnership(this, QQmlEngine::CppOwnership);
    showSession(context, new SessionFollower(context.runners, reference));
}

SessionTab::SessionTab(const SessionContext& context, const DraftPlace& place, QObject* parent)
    : QObject(parent), m_key(QStringLiteral("draft|") + QUuid::createUuid().toString(QUuid::WithoutBraces)),
      m_draft(new SessionDraft(context.runners, place, this)), m_composer(new Composer(context.downloads, context.quickLook, this)) {
    QQmlEngine::setObjectOwnership(this, QQmlEngine::CppOwnership);
    m_composer->sendTo(m_draft);
    connect(m_draft, &SessionDraft::started, this, [this, context](SessionFollower* follower) {
        std::exchange(m_draft, nullptr)->deleteLater();
        showSession(context, follower);
        emit changed();
        emit becameSession();
    });
}

void SessionTab::showSession(const SessionContext& context, SessionFollower* follower) {
    follower->setParent(this);
    m_key = follower->reference().key();
    m_follower = follower;
    m_files = new SessionFiles(*follower, context.downloads, context.quickLook, this);
    m_transcript = new TranscriptBridge(*follower, *m_files, context.settings, context.runners, this);
    m_bar = new SessionBar(*follower, this);
    for (QObject* shown : QObjectList{follower, m_files, m_transcript, m_bar}) {
        QQmlEngine::setObjectOwnership(shown, QQmlEngine::CppOwnership);
    }
    m_composer->sendTo(follower);
    follower->setReading(m_isSeen);
    connect(follower, &SessionFollower::changed, this, &SessionTab::changed);
    connect(m_transcript, &TranscriptBridge::sessionLinkOpened, this, &SessionTab::sessionLinkOpened);
}

QString SessionTab::title() const {
    if (m_follower != nullptr) {
        return m_follower->title();
    }
    return isDashboard() ? tr("Dashboard") : tr("New Session");
}

QString SessionTab::help() const {
    if (m_follower == nullptr) {
        return title();
    }
    const QString location = m_follower->location();
    return location.isEmpty() ? title() : title() + u'\n' + location;
}

DraftPlace SessionTab::placeForAnother() const {
    if (m_follower != nullptr) {
        return {.runnerId = m_follower->reference().runnerId,
                .folder = m_follower->folder(),
                .lineId = m_follower->summary().value_or(SessionSummary()).lineId,
                .options = m_composer->options()};
    }
    if (m_draft != nullptr) {
        const RunnerLink* link = m_draft->link();
        return {.runnerId = link == nullptr ? QString() : link->linkId(),
                .folder = m_draft->folder(),
                .lineId = m_draft->lineId(),
                .options = m_composer->options()};
    }
    return {};
}

void SessionTab::setSeen(bool seen) {
    if (seen == m_isSeen) {
        return;
    }
    m_isSeen = seen;
    if (m_follower != nullptr) {
        m_follower->setReading(seen);
    }
    emit seenChanged();
}
