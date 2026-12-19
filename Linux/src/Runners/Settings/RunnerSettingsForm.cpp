#include "Runners/Settings/RunnerSettingsForm.h"

#include "Runners/FailureText.h"

#include <QCoro/QCoroFuture>
#include <QDateTime>
#include <QJsonObject>
#include <QLocale>

#include <algorithm>

namespace {

constexpr int secondsPerMinute = 60;

QStringList parsedAddresses(const QString& text) {
    QStringList addresses;
    for (const QString& part : text.split(u',', Qt::SkipEmptyParts)) {
        if (const QString address = part.trimmed(); !address.isEmpty()) {
            addresses.append(address);
        }
    }
    return addresses;
}

} // namespace

void RunnerSettingsForm::setLink(RunnerLink* link) {
    if (link == m_link) {
        return;
    }
    if (!m_link.isNull()) {
        m_link->disconnect(this);
    }
    m_link = link;
    m_failure.clear();
    m_attachmentsSummary.clear();
    if (link != nullptr) {
        connect(link, &RunnerLink::settingsChanged, this, &RunnerSettingsForm::changed);
        connect(link, &RunnerLink::settingsChanged, this, &RunnerSettingsForm::reset);
        connect(link, &RunnerLink::statusChanged, this, &RunnerSettingsForm::loadAttachments);
        loadAttachments();
    }
    emit linkChanged();
    emit changed();
    emit reset();
}

QString RunnerSettingsForm::usageText(qint64 files, qint64 bytes) {
    const QString size = QLocale().formattedDataSize(bytes, 1, QLocale::DataSizeSIFormat);
    if (files == 0) {
        return tr("No saved files");
    }
    return files == 1 ? tr("1 file using %1").arg(size) : tr("%1 files using %2").arg(files).arg(size);
}

RunnerSettings RunnerSettingsForm::settings() const {
    return m_link.isNull() ? RunnerSettings() : m_link->settings().value_or(RunnerSettings());
}

int RunnerSettingsForm::closeAfterMinutes() const {
    return std::max(1, settings().closeIdleSessionsAfter / secondsPerMinute);
}

bool RunnerSettingsForm::changesNetwork(const QString& addresses, int port) const {
    return parsedAddresses(addresses) != settings().listenAddresses || port != settings().listenPort;
}

void RunnerSettingsForm::saveNetwork(const QString& addresses, int port) {
    RunnerSettings changed = settings();
    changed.listenAddresses = parsedAddresses(addresses);
    changed.listenPort = port;
    save(changed);
}

void RunnerSettingsForm::allowRunners(bool allow) {
    RunnerSettings changed = settings();
    changed.allowRunners = allow;
    save(changed);
}

void RunnerSettingsForm::closeIdleSessionsAfter(int minutes) {
    RunnerSettings changed = settings();
    changed.closeIdleSessionsAfter = minutes * secondsPerMinute;
    save(changed);
}

QCoro::Task<> RunnerSettingsForm::save(RunnerSettings changed) {
    if (!hasSettings()) {
        co_return;
    }
    const QPointer<RunnerSettingsForm> self(this);
    m_failure.clear();
    const std::optional<Failure> failure = co_await m_link->update(changed);
    if (self.isNull()) {
        co_return;
    }
    m_failure = failure ? describeFailure(*failure) : QString();
    emit this->changed();
    if (failure) {
        emit reset();
    }
}

void RunnerSettingsForm::clearAttachments(QDate before) {
    const QString time = before.startOfDay().toUTC().toString(Qt::ISODate);
    askAboutAttachments(QStringLiteral("attachments/clear"), {{QStringLiteral("before"), time}});
}

void RunnerSettingsForm::loadAttachments() {
    askAboutAttachments(QStringLiteral("attachments/usage"), {});
}

QCoro::Task<> RunnerSettingsForm::askAboutAttachments(QString method, QJsonObject params) {
    const QPointer<RunnerSettingsForm> self(this);
    const QPointer<RunnerLink> link = m_link;
    const RunnerConnection::Ptr connection = link.isNull() ? nullptr : link->connection();
    if (!connection) {
        co_return;
    }
    const RunnerConnection::Answer answer = co_await connection->call(method, params);
    if (self.isNull() || m_link != link) {
        co_return;
    }
    if (answer.succeeded()) {
        m_attachmentsSummary = usageText(answer.value().value(u"files").toInteger(), answer.value().value(u"bytes").toInteger());
    } else {
        m_failure = describeFailure(answer.failure());
    }
    emit changed();
}
