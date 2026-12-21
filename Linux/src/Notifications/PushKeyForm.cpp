#include "Notifications/PushKeyForm.h"

#include "Runners/FailureText.h"
#include "Shared/PortalFileChooser.h"

#include <QFile>
#include <QFileInfo>
#include <QRegularExpression>

#include <utility>

namespace {

// Far above any key Apple gives, and keeps a wrong choice from being read whole.
constexpr qint64 largestKey = qint64{16} * 1024;

} // namespace

void PushKeyForm::setLink(RunnerLink* link) {
    if (link == m_link) {
        return;
    }
    if (!m_link.isNull()) {
        m_link->disconnect(this);
        m_link->notifications()->disconnect(this);
    }
    m_link = link;
    m_key.reset();
    m_namedKeyId.clear();
    m_failure.clear();
    if (link != nullptr) {
        connect(link->notifications(), &RunnerNotifications::changed, this, &PushKeyForm::changed);
        connect(link, &RunnerLink::settingsChanged, this, &PushKeyForm::changed);
    }
    emit linkChanged();
    emit changed();
}

bool PushKeyForm::offersExpiryWarnings() const {
    return !m_link.isNull() && m_link->settings() && m_link->settings()->buildExpiryWarnings.has_value();
}

bool PushKeyForm::warnsBeforeExpiry() const {
    if (m_link.isNull()) {
        return false;
    }
    const std::optional<RunnerSettings>& settings = m_link->settings();
    return settings && settings->buildExpiryWarnings.value_or(false);
}

QString PushKeyForm::keyIdFromName(const QString& fileName) {
    static const QRegularExpression apple(QStringLiteral("^AuthKey_([A-Z0-9]{10})(?![A-Za-z0-9])"));
    return apple.match(fileName).captured(1);
}

void PushKeyForm::choose(QWindow* window) {
    read(window);
}

QCoro::Task<> PushKeyForm::read(QWindow* window) {
    const QPointer<PushKeyForm> self(this);
    const PortalFileChooser::Request request{.title = tr("Choose an Apple Push Key"), .acceptLabel = tr("Choose"), .currentFolder = {}};
    const QStringList chosen = co_await PortalFileChooser::open(request, window);
    if (self.isNull() || chosen.isEmpty()) {
        co_return;
    }
    QFile file(chosen.constFirst());
    if (!file.open(QIODevice::ReadOnly) || file.size() > largestKey) {
        setFailure(tr("That file can’t be read as a key. Choose the .p8 file Apple gave you."));
        co_return;
    }
    m_key = QString::fromUtf8(file.read(largestKey));
    m_namedKeyId = keyIdFromName(QFileInfo(file).fileName());
    m_failure.clear();
    emit changed();
}

void PushKeyForm::give(const QString& keyId, const QString& teamId) {
    if (!m_key || m_link.isNull()) {
        return;
    }
    const QString key = *m_key;
    const QString keyIdGiven = keyId.trimmed().toUpper();
    const QString teamIdGiven = teamId.trimmed().toUpper();
    RunnerNotifications* notifications = m_link->notifications();
    act([notifications, key, keyIdGiven, teamIdGiven] { return notifications->setKey(key, keyIdGiven, teamIdGiven); }, true);
}

void PushKeyForm::cancel() {
    m_key.reset();
    m_namedKeyId.clear();
    m_failure.clear();
    emit changed();
}

void PushKeyForm::remove() {
    if (!m_link.isNull()) {
        RunnerNotifications* notifications = m_link->notifications();
        act([notifications] { return notifications->removeKey(); }, false);
    }
}

void PushKeyForm::warnBeforeExpiry(bool warn) {
    if (m_link.isNull() || !m_link->settings()) {
        return;
    }
    RunnerSettings changed = *m_link->settings();
    changed.buildExpiryWarnings = warn;
    const RunnerLink::Ptr link = m_link->shared_from_this();
    act([link, changed] { return link->update(changed); }, false);
}

QCoro::Task<> PushKeyForm::act(std::function<QCoro::Task<std::optional<Failure>>()> action, bool forgetsKey) {
    const QPointer<PushKeyForm> self(this);
    setFailure({});
    const std::optional<Failure> failure = co_await action();
    if (self.isNull()) {
        co_return;
    }
    if (!failure && forgetsKey) {
        m_key.reset();
        m_namedKeyId.clear();
    }
    setFailure(failure ? describeFailure(*failure) : QString());
}

void PushKeyForm::setFailure(const QString& failure) {
    m_failure = failure;
    emit changed();
}
