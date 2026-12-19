#pragma once

#include "FirstRun/FirstRun.h"
#include "Pairing/DeviceKeyring.h"
#include "Runners/RunnersStore.h"
#include "Runners/ThisComputer/LocalRunnerService.h"

#include <QCoro/QCoroTask>
#include <QObject>
#include <QSettings>
#include <QtQmlIntegration>

// What every window shares, from launch until the app quits.
class AppSession : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("main makes it")

    Q_PROPERTY(RunnersStore* runners READ runners CONSTANT)
    Q_PROPERTY(LocalRunnerService* localRunner READ localRunner CONSTANT)
    Q_PROPERTY(FirstRun* firstRun READ firstRun CONSTANT)

public:
    explicit AppSession(QSettings& settings);

    // Connects to every runner, and opens the first run when it's needed. The windows are made by
    // then.
    QCoro::Task<> start();

    [[nodiscard]] RunnersStore* runners() { return &m_runners; }
    [[nodiscard]] LocalRunnerService* localRunner() { return &m_localRunner; }
    [[nodiscard]] FirstRun* firstRun() { return &m_firstRun; }

private:
    SecretServiceKeyring m_keyring;
    RunnersStore m_runners;
    LocalRunnerService m_localRunner;
    FirstRun m_firstRun;
};
