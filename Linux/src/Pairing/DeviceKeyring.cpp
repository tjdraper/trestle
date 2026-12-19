#include "Pairing/DeviceKeyring.h"

#include "Protocol/JsonReading.h"

#include <QCoro/QCoroSignal>
#include <QDBusConnection>
#include <QDBusConnectionInterface>
#include <QDBusInterface>
#include <QDBusReply>
#include <QDBusVariant>
#include <QJsonArray>
#include <QJsonDocument>
#include <QJsonObject>
#include <QLoggingCategory>
#include <qtkeychain/keychain.h>

#include <algorithm>
#include <memory>

namespace {

Q_LOGGING_CATEGORY(lcPairing, "trestle.pairing")

const QString keyringService = QStringLiteral("Trestle");
// One item for every runner, since qtkeychain can't list what's kept under a service.
const QString keyringItem = QStringLiteral("Paired runners");

// qtkeychain reports a backend whenever libsecret loads, so the bus is asked instead.
bool isAvailable() {
    QDBusConnectionInterface* bus = QDBusConnection::sessionBus().interface();
    if (bus == nullptr) {
        return false;
    }
    const QStringList services{QStringLiteral("org.freedesktop.secrets"), QStringLiteral("org.kde.kwalletd6"),
                               QStringLiteral("org.kde.kwalletd5")};
    const QDBusReply<QStringList> activatable = bus->activatableServiceNames();
    return std::ranges::any_of(services, [&](const QString& name) {
        return bus->isServiceRegistered(name) || (activatable.isValid() && activatable.value().contains(name));
    });
}

// libsecret answers a lookup whose unlock prompt was dismissed as if nothing were there, so an item
// not found is checked against the default collection being locked.
bool isDefaultCollectionLocked() {
    QDBusInterface properties(QStringLiteral("org.freedesktop.secrets"), QStringLiteral("/org/freedesktop/secrets/aliases/default"),
                              QStringLiteral("org.freedesktop.DBus.Properties"), QDBusConnection::sessionBus());
    const QDBusReply<QDBusVariant> locked =
        properties.call(QStringLiteral("Get"), QStringLiteral("org.freedesktop.Secret.Collection"), QStringLiteral("Locked"));
    return locked.isValid() && locked.value().variant().toBool();
}

template <typename Job> std::unique_ptr<Job> makeJob() {
    auto job = std::make_unique<Job>(keyringService);
    job->setAutoDelete(false);
    job->setInsecureFallback(false);
    job->setKey(keyringItem);
    return job;
}

DeviceKeyring::Status failed(QKeychain::Error error) {
    switch (error) {
    case QKeychain::AccessDenied:
    case QKeychain::AccessDeniedByUser:
        return DeviceKeyring::Status::Locked;
    case QKeychain::NoBackendAvailable:
        return DeviceKeyring::Status::Unavailable;
    default:
        return DeviceKeyring::Status::Failed;
    }
}

} // namespace

QByteArray encodeCredentials(const QList<DeviceCredential>& credentials) {
    QJsonArray encoded;
    for (const DeviceCredential& credential : credentials) {
        encoded.append(QJsonObject{
            {QStringLiteral("name"), credential.runner.name},
            {QStringLiteral("addresses"), QJsonArray::fromStringList(credential.runner.addresses)},
            {QStringLiteral("pin"), QString::fromLatin1(credential.runner.pin.toBase64())},
            {QStringLiteral("deviceId"), credential.runner.deviceId},
            {QStringLiteral("key"), QString::fromLatin1(credential.key.privateForm().toBase64())},
            {QStringLiteral("sealedPresenceKey"), QString::fromLatin1(credential.sealedPresenceKey.toBase64())},
        });
    }
    return QJsonDocument(encoded).toJson(QJsonDocument::Compact);
}

std::optional<QList<DeviceCredential>> decodeCredentials(const QByteArray& encoded) {
    const QJsonDocument document = QJsonDocument::fromJson(encoded);
    if (!document.isArray()) {
        return std::nullopt;
    }
    QList<DeviceCredential> credentials;
    for (const auto& value : document.array()) {
        const QJsonObject kept = value.toObject();
        const PairedRunner runner{
            .name = kept.value(u"name").toString(),
            .addresses = JsonReading::strings(kept.value(u"addresses")),
            .pin = JsonReading::keyHash(kept.value(u"pin")),
            .deviceId = kept.value(u"deviceId").toString(),
        };
        const std::optional<DeviceKey> key = DeviceKey::read(QByteArray::fromBase64(kept.value(u"key").toString().toLatin1()));
        if (!key || runner.pin.isEmpty() || runner.deviceId.isEmpty() || runner.addresses.isEmpty()) {
            return std::nullopt;
        }
        const QByteArray sealed = QByteArray::fromBase64(kept.value(u"sealedPresenceKey").toString().toLatin1());
        credentials.append({.runner = runner, .key = *key, .sealedPresenceKey = sealed});
    }
    return credentials;
}

QCoro::Task<DeviceKeyring::Reading> SecretServiceKeyring::read() {
    if (!isAvailable()) {
        co_return Reading{.status = Status::Unavailable, .credentials = {}};
    }
    const std::unique_ptr<QKeychain::ReadPasswordJob> job = makeJob<QKeychain::ReadPasswordJob>();
    job->start();
    co_await qCoro(job.get(), &QKeychain::Job::finished);
    if (job->error() == QKeychain::EntryNotFound) {
        co_return Reading{.status = isDefaultCollectionLocked() ? Status::Locked : Status::Done, .credentials = {}};
    }
    if (job->error() != QKeychain::NoError) {
        qCWarning(lcPairing) << "Couldn't read the paired runners from the Secret Service:" << job->error();
        co_return Reading{.status = failed(job->error()), .credentials = {}};
    }
    const std::optional<QList<DeviceCredential>> credentials = decodeCredentials(job->binaryData());
    if (!credentials) {
        qCWarning(lcPairing) << "The paired runners in the Secret Service aren't readable";
        co_return Reading{.status = Status::Failed, .credentials = {}};
    }
    co_return Reading{.status = Status::Done, .credentials = *credentials};
}

QCoro::Task<DeviceKeyring::Status> SecretServiceKeyring::write(QList<DeviceCredential> credentials) {
    if (!isAvailable()) {
        co_return Status::Unavailable;
    }
    const std::unique_ptr<QKeychain::WritePasswordJob> job = makeJob<QKeychain::WritePasswordJob>();
    job->setBinaryData(encodeCredentials(credentials));
    job->start();
    co_await qCoro(job.get(), &QKeychain::Job::finished);
    if (job->error() == QKeychain::NoError) {
        co_return Status::Done;
    }
    qCWarning(lcPairing) << "Couldn't keep the paired runners in the Secret Service:" << job->error();
    // A write never finds nothing, so a missing entry here can only be a refused unlock.
    co_return job->error() == QKeychain::EntryNotFound ? Status::Locked : failed(job->error());
}
