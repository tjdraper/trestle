#pragma once

#include "Protocol/DeviceKey.h"
#include "Protocol/RunnerConnection.h"

#include <QCoro/QCoroTask>
#include <QList>

#include <optional>

// What this device keeps to sign in to one runner it paired with: the runner's addresses, its key
// pin, the ID it gave this device, and this device's key for it. The pin is kept with the key,
// rather than in a file any program running as the user could change to point the app at its own
// key. Each runner gets a key of its own, so two runners can't tell they share a device.
struct DeviceCredential {
    PairedRunner runner;
    // Signs in, without asking, since the app connects in the background.
    DeviceKey key;
    // This device's PresenceKey for it, sealed with the account password, or empty for a runner paired
    // before the app had them.
    QByteArray sealedPresenceKey;
};

// Every `DeviceCredential`, in the Secret Service (§8 of the plan). Never written to a file instead:
// with no Secret Service, the app can't pair. Tests answer with a fake.
class DeviceKeyring {
public:
    enum class Status : quint8 {
        Done,
        // The keyring is locked, and unlocking it was refused or its prompt dismissed.
        Locked,
        // No Secret Service answers on the session bus.
        Unavailable,
        Failed,
    };

    struct Reading {
        Status status = Status::Failed;
        QList<DeviceCredential> credentials;
    };

    DeviceKeyring() = default;
    DeviceKeyring(const DeviceKeyring&) = delete;
    DeviceKeyring& operator=(const DeviceKeyring&) = delete;
    DeviceKeyring(DeviceKeyring&&) = delete;
    DeviceKeyring& operator=(DeviceKeyring&&) = delete;
    virtual ~DeviceKeyring() = default;

    // A locked keyring asks to be unlocked through the desktop's own prompt.
    [[nodiscard]] virtual QCoro::Task<Reading> read() = 0;
    // Replaces every credential kept.
    [[nodiscard]] virtual QCoro::Task<Status> write(QList<DeviceCredential> credentials) = 0;
};

// The form the credentials take in the keyring's one item, which holds private keys.
[[nodiscard]] QByteArray encodeCredentials(const QList<DeviceCredential>& credentials);
// None for something that isn't what `encodeCredentials` makes.
[[nodiscard]] std::optional<QList<DeviceCredential>> decodeCredentials(const QByteArray& encoded);

// The desktop's Secret Service, through qtkeychain: gnome-keyring, KWallet, or KeePassXC.
class SecretServiceKeyring : public DeviceKeyring {
public:
    [[nodiscard]] QCoro::Task<Reading> read() override;
    [[nodiscard]] QCoro::Task<Status> write(QList<DeviceCredential> credentials) override;
};
