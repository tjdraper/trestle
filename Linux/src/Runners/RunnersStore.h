#pragma once

#include "Pairing/AccountPassword.h"
#include "Pairing/DeviceKeyring.h"
#include "Protocol/PairingCode.h"
#include "Runners/RunnerLink.h"

#include <QCoro/QCoroTask>
#include <QList>
#include <QObject>
#include <QString>
#include <QtQmlIntegration>

#include <functional>
#include <memory>
#include <optional>

// Every runner the app uses, connected at once: the one on this computer, and each runner this
// device paired with, whose credentials live in the keyring.
class RunnersStore : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("The app has one")

    Q_PROPERTY(QList<RunnerLink*> links READ links NOTIFY linksChanged)
    Q_PROPERTY(RunnerLink* local READ local CONSTANT)
    Q_PROPERTY(bool hasPaired READ hasPaired NOTIFY linksChanged)
    Q_PROPERTY(QString pairedNames READ pairedNames NOTIFY linksChanged)
    // The first paired runner's link, or empty with none.
    Q_PROPERTY(QString firstPairedId READ firstPairedId NOTIFY linksChanged)
    Q_PROPERTY(RunnerLink* chosen READ chosen NOTIFY chosenChanged)
    Q_PROPERTY(int chosenIndex READ chosenIndex WRITE chooseAt NOTIFY chosenChanged)
    Q_PROPERTY(QString loadFailure READ loadFailure NOTIFY loadFailureChanged)

public:
    using CheckPassword = std::function<QCoro::Task<AccountPassword::Check>(QString)>;

    // Tests pass their own password check.
    explicit RunnersStore(DeviceKeyring& keyring, RunnerLink::Ptr local, CheckPassword checkPassword = &AccountPassword::check);
    ~RunnersStore() override;
    Q_DISABLE_COPY_MOVE(RunnersStore)

    // Connects to this computer's runner, and once the keyring answers, to each one paired.
    QCoro::Task<> start();
    // Reads the keyring again, such as after a person unlocked it.
    Q_INVOKABLE void loadAgain();

    // Pairs with the runner a code names, and starts following it with the connection pairing
    // signed in. The account password seals the key that later proves a person is here, and is kept
    // nowhere.
    [[nodiscard]] QCoro::Task<Outcome<RunnerLink*>> pair(PairingCode code, QString password);
    // Forgets a paired runner, after revoking this device there when it's reachable, so the runner
    // doesn't keep listing a device that's gone.
    Q_INVOKABLE void forget(const QString& linkId);

    // Tells every runner, now and as it connects, whether someone is using this computer.
    void setAtComputer(bool isAtComputer);

    [[nodiscard]] QList<RunnerLink*> links() const;
    [[nodiscard]] RunnerLink* local() const { return m_local.get(); }
    [[nodiscard]] bool hasPaired() const { return !m_paired.isEmpty(); }
    [[nodiscard]] QString pairedNames() const;
    [[nodiscard]] QString firstPairedId() const { return m_paired.isEmpty() ? QString() : m_paired.constFirst().link->linkId(); }
    // The runner the window shows, which is this computer's until another is chosen.
    [[nodiscard]] RunnerLink* chosen() const;
    [[nodiscard]] int chosenIndex() const;
    void chooseAt(int index);
    Q_INVOKABLE void choose(const QString& linkId);
    [[nodiscard]] QString loadFailure() const { return m_loadFailure; }

signals:
    void linksChanged();
    void chosenChanged();
    void loadFailureChanged();

private:
    struct Paired {
        DeviceCredential credential;
        RunnerLink::Ptr link;
    };

    // False when the keyring couldn't be read, when nothing is written to it either, since that
    // would replace the runners it holds.
    [[nodiscard]] QCoro::Task<bool> load();
    QCoro::Task<> loadIfNeeded();
    QCoro::Task<> forgetPaired(QString linkId);
    [[nodiscard]] QCoro::Task<bool> save(QList<Paired> paired);

    DeviceKeyring& m_keyring;
    RunnerLink::Ptr m_local;
    CheckPassword m_checkPassword;
    QList<Paired> m_paired;
    QString m_chosenId;
    QString m_loadFailure;
    bool m_isAtComputer = false;
    bool m_isLoaded = false;
    bool m_isLoading = false;
};
