#pragma once

#include "Runners/RunnersStore.h"

#include <QCoro/QCoroTask>
#include <QObject>
#include <QPointer>
#include <QString>
#include <QWindow>
#include <QtQmlIntegration>

// Pairing with a runner on another computer, from the code its pairing window shows.
class AddRunnerForm : public QObject {
    Q_OBJECT
    QML_ELEMENT

    Q_PROPERTY(RunnersStore* runners MEMBER m_runners REQUIRED)
    Q_PROPERTY(QString code READ code WRITE setCode NOTIFY codeChanged)
    Q_PROPERTY(bool isPairing READ isPairing NOTIFY changed)
    Q_PROPERTY(QString failure READ failure NOTIFY changed)

public:
    using QObject::QObject;

    // With the account password, which is passed on and kept nowhere.
    Q_INVOKABLE void pair(const QString& password);
    // Asks for a picture, such as a screenshot of another device's code, and reads its QR code.
    Q_INVOKABLE void choosePicture(QWindow* window);

    [[nodiscard]] QString code() const { return m_code; }
    void setCode(const QString& code);
    [[nodiscard]] bool isPairing() const { return m_isPairing; }
    [[nodiscard]] QString failure() const { return m_failure; }

signals:
    void codeChanged();
    void changed();
    void paired(RunnerLink* link);

private:
    QCoro::Task<> pairWith(PairingCode code, QString password);
    QCoro::Task<> readPicture(QWindow* window);
    void setFailure(const QString& failure);

    QPointer<RunnersStore> m_runners;
    QString m_code;
    QString m_failure;
    bool m_isPairing = false;
};
