#pragma once

#include "Runners/RunnerLink.h"

#include <QCoro/QCoroTask>
#include <QDate>
#include <QObject>
#include <QPointer>
#include <QString>
#include <QtQmlIntegration>

// A runner's settings as a person changes them: where it listens, whether other runners may drive
// it, when it closes idle sessions, and the space attachments take (spec §6 and §11).
class RunnerSettingsForm : public QObject {
    Q_OBJECT
    QML_ELEMENT

    Q_PROPERTY(RunnerLink* link READ link WRITE setLink NOTIFY linkChanged REQUIRED)
    Q_PROPERTY(bool hasSettings READ hasSettings NOTIFY changed)
    Q_PROPERTY(QString listenAddresses READ listenAddresses NOTIFY changed)
    Q_PROPERTY(int listenPort READ listenPort NOTIFY changed)
    Q_PROPERTY(bool allowsRunners READ allowsRunners NOTIFY changed)
    Q_PROPERTY(int closeAfterMinutes READ closeAfterMinutes NOTIFY changed)
    Q_PROPERTY(QString attachmentsSummary READ attachmentsSummary NOTIFY changed)
    Q_PROPERTY(QString failure READ failure NOTIFY changed)

public:
    using QObject::QObject;

    // `addresses` are separated by commas.
    Q_INVOKABLE void saveNetwork(const QString& addresses, int port);
    [[nodiscard]] Q_INVOKABLE bool changesNetwork(const QString& addresses, int port) const;
    // Turning it on needs a person, so only a person's choice in the app calls this (spec §5).
    Q_INVOKABLE void allowRunners(bool allow);
    Q_INVOKABLE void closeIdleSessionsAfter(int minutes);
    // Deletes the attachment files saved before the day began here.
    Q_INVOKABLE void clearAttachments(QDate before);

    [[nodiscard]] RunnerLink* link() const { return m_link; }
    void setLink(RunnerLink* link);
    [[nodiscard]] bool hasSettings() const { return !m_link.isNull() && m_link->settings().has_value(); }
    [[nodiscard]] QString listenAddresses() const { return settings().listenAddresses.join(QStringLiteral(", ")); }
    [[nodiscard]] int listenPort() const { return settings().listenPort; }
    [[nodiscard]] bool allowsRunners() const { return settings().allowRunners; }
    [[nodiscard]] int closeAfterMinutes() const;
    [[nodiscard]] QString attachmentsSummary() const { return m_attachmentsSummary; }
    [[nodiscard]] QString failure() const { return m_failure; }

signals:
    void linkChanged();
    void changed();
    // The controls should show the runner's settings again: they changed, or the runner refused a
    // change. Apart from `changed`, so nothing else undoes what a person is typing.
    void reset();

private:
    [[nodiscard]] static QString usageText(qint64 files, qint64 bytes);
    [[nodiscard]] RunnerSettings settings() const;
    QCoro::Task<> save(RunnerSettings changed);
    QCoro::Task<> askAboutAttachments(QString method, QJsonObject params);
    void loadAttachments();

    QPointer<RunnerLink> m_link;
    QString m_attachmentsSummary;
    QString m_failure;
};
