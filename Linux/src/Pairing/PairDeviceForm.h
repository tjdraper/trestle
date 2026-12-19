#pragma once

#include "Runners/RunnerLink.h"

#include <QCoro/QCoroTask>
#include <QDateTime>
#include <QObject>
#include <QPointer>
#include <QString>
#include <QTimer>
#include <QtQmlIntegration>

// Opens a pairing window on a runner and holds its code, until a device pairs or the window expires
// (spec §12). This computer's account password proves a person is here (spec §5): its own runner
// checks it, and for another computer's it unseals the key that signs the proof.
class PairDeviceForm : public QObject {
    Q_OBJECT
    QML_ELEMENT

    Q_PROPERTY(RunnerLink* link READ link WRITE setLink NOTIFY linkChanged REQUIRED)
    Q_PROPERTY(bool allowsRunners READ allowsRunners NOTIFY changed)
    Q_PROPERTY(bool listens READ listens NOTIFY changed)
    Q_PROPERTY(bool isOpening READ isOpening NOTIFY changed)
    Q_PROPERTY(bool isOpen READ isOpen NOTIFY changed)
    Q_PROPERTY(QString code READ code NOTIFY changed)
    Q_PROPERTY(int secondsLeft READ secondsLeft NOTIFY changed)
    Q_PROPERTY(QString pairedName READ pairedName NOTIFY changed)
    Q_PROPERTY(QString failure READ failure NOTIFY changed)

public:
    explicit PairDeviceForm(QObject* parent = nullptr);
    ~PairDeviceForm() override;
    Q_DISABLE_COPY_MOVE(PairDeviceForm)

    // Only a person's choice in the app's own dialog calls this. The password goes to no runner but
    // this computer's, and is kept nowhere.
    Q_INVOKABLE void open(const QString& password, bool forRunner);
    Q_INVOKABLE void copyCode() const;

    [[nodiscard]] RunnerLink* link() const { return m_link; }
    void setLink(RunnerLink* link);
    [[nodiscard]] bool allowsRunners() const;
    [[nodiscard]] bool listens() const;
    [[nodiscard]] bool isOpening() const { return m_isOpening; }
    [[nodiscard]] bool isOpen() const { return !m_pairingId.isEmpty(); }
    // A secret until it's used or expires, so it's never logged.
    [[nodiscard]] QString code() const { return m_code; }
    [[nodiscard]] int secondsLeft() const;
    [[nodiscard]] QString pairedName() const { return m_pairedName; }
    [[nodiscard]] QString failure() const { return m_failure; }

signals:
    void linkChanged();
    void changed();

private:
    QCoro::Task<> askForWindow(QString password, bool forRunner);
    // What goes in `pairing/open` to prove a person is here.
    [[nodiscard]] static QCoro::Task<Outcome<QJsonObject>> prove(RunnerConnection::Ptr connection,
                                                                 std::optional<RunnerLink::Presence> presence, QString password);
    void hearPaired(const QString& pairingId, const QString& deviceName);

    QPointer<RunnerLink> m_link;
    QTimer m_countdown;
    QString m_pairingId;
    QString m_code;
    QDateTime m_expiresAt;
    // The last device that paired, which the runner can say before it answers with the window.
    QString m_lastPairingId;
    QString m_lastDeviceName;
    QString m_pairedName;
    QString m_failure;
    bool m_isOpening = false;
};
