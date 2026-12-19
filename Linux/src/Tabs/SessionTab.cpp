#include "Tabs/SessionTab.h"

#include <QQmlEngine>
#include <QUuid>

#include <utility>

const QString SessionTab::dashboardKey = QStringLiteral("dashboard");

SessionTab::SessionTab(QObject* parent) : QObject(parent), m_key(dashboardKey) {
    QQmlEngine::setObjectOwnership(this, QQmlEngine::CppOwnership);
}

SessionTab::SessionTab(RunnersStore& runners, const SessionReference& reference, QObject* parent) : QObject(parent) {
    QQmlEngine::setObjectOwnership(this, QQmlEngine::CppOwnership);
    showSession(runners, reference);
}

SessionTab::SessionTab(RunnersStore& runners, const QString& runnerId, const QString& folder, QObject* parent)
    : QObject(parent), m_key(QStringLiteral("draft|") + QUuid::createUuid().toString(QUuid::WithoutBraces)),
      m_draft(new SessionDraft(runners, runnerId, folder, this)) {
    QQmlEngine::setObjectOwnership(this, QQmlEngine::CppOwnership);
    connect(m_draft, &SessionDraft::started, this, [this, &runners](const SessionReference& reference) {
        std::exchange(m_draft, nullptr)->deleteLater();
        showSession(runners, reference);
        emit changed();
        emit becameSession();
    });
}

void SessionTab::showSession(RunnersStore& runners, const SessionReference& reference) {
    m_key = reference.key();
    m_follower = new SessionFollower(runners, reference, this);
    m_follower->setReading(m_isSeen);
    connect(m_follower, &SessionFollower::changed, this, &SessionTab::changed);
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
