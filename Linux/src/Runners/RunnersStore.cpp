#include "Runners/RunnersStore.h"

#include "Pairing/PresenceKey.h"
#include "Runners/ThisDevice.h"

#include <QCoro/QCoroFuture>
#include <QLoggingCategory>
#include <QtConcurrentRun>

#include <algorithm>
#include <utility>

namespace {
Q_LOGGING_CATEGORY(lcRunners, "trestle.runners")
}

RunnersStore::RunnersStore(DeviceKeyring& keyring, RunnerLink::Ptr local, CheckPassword checkPassword)
    : m_keyring(keyring), m_local(std::move(local)), m_checkPassword(std::move(checkPassword)), m_chosenId(m_local->linkId()) {
    // The chosen one can go with the links, and its place can change.
    connect(this, &RunnersStore::linksChanged, this, &RunnersStore::chosenChanged);
}

RunnersStore::~RunnersStore() {
    // A link keeps itself while it's connecting, so it has to be told.
    for (RunnerLink* link : links()) {
        link->stop();
    }
}

QCoro::Task<> RunnersStore::start() {
    m_local->start();
    co_await load();
}

void RunnersStore::loadAgain() {
    loadIfNeeded();
}

QCoro::Task<> RunnersStore::loadIfNeeded() {
    if (!m_isLoaded) {
        co_await load();
    }
}

QCoro::Task<bool> RunnersStore::load() {
    if (m_isLoaded || m_isLoading) {
        co_return m_isLoaded;
    }
    m_isLoading = true;
    const DeviceKeyring::Reading reading = co_await m_keyring.read();
    m_isLoading = false;
    switch (reading.status) {
    case DeviceKeyring::Status::Done:
        m_loadFailure.clear();
        m_isLoaded = true;
        break;
    case DeviceKeyring::Status::Locked:
        m_loadFailure = tr("The runners this computer paired with are in your keyring, which is locked.");
        break;
    case DeviceKeyring::Status::Unavailable:
        m_loadFailure = tr("Pairing needs a keyring to keep this computer’s keys in, such as GNOME Keyring, and none is running.");
        break;
    case DeviceKeyring::Status::Failed:
        m_loadFailure = tr("The runners this computer paired with couldn’t be read from your keyring.");
        break;
    }
    emit loadFailureChanged();
    qCInfo(lcRunners) << "Read" << reading.credentials.size() << "paired runners, keyring status" << static_cast<int>(reading.status);
    if (!m_isLoaded) {
        co_return false;
    }
    QList<DeviceCredential> credentials = reading.credentials;
    std::ranges::sort(credentials, [](const DeviceCredential& left, const DeviceCredential& right) {
        return QString::localeAwareCompare(left.runner.name, right.runner.name) < 0;
    });
    for (const DeviceCredential& credential : std::as_const(credentials)) {
        const RunnerLink::Ptr link = RunnerLink::paired(credential);
        link->setAtComputer(m_isAtComputer);
        m_paired.append({.credential = credential, .link = link});
        link->start();
    }
    emit linksChanged();
    co_return true;
}

QCoro::Task<bool> RunnersStore::save(QList<Paired> paired) {
    QList<DeviceCredential> credentials;
    for (const Paired& kept : std::as_const(paired)) {
        credentials.append(kept.credential);
    }
    const DeviceKeyring::Status status = co_await m_keyring.write(credentials);
    co_return status == DeviceKeyring::Status::Done;
}

QCoro::Task<Outcome<RunnerLink*>> RunnersStore::pair(PairingCode code, QString password) {
    // All before the code is used up, since a pairing that can't be kept is no use.
    const bool isLoaded = co_await load();
    if (!isLoaded) {
        co_return Failure{.kind = Failure::Kind::Keyring, .message = {}, .data = {}};
    }
    const AccountPassword::Check checked = co_await m_checkPassword(password);
    if (checked != AccountPassword::Check::Right) {
        const bool isWrong = checked == AccountPassword::Check::Wrong;
        co_return Failure{.kind = isWrong ? Failure::Kind::Password : Failure::Kind::PasswordCheck, .message = {}, .data = {}};
    }
    const std::optional<DeviceKey> key = DeviceKey::generate();
    const std::optional<DeviceKey> presenceKey = DeviceKey::generate();
    QByteArray sealed;
    if (presenceKey) {
        sealed = co_await QtConcurrent::run(PresenceKey::seal, *presenceKey, password);
    }
    if (!key || !presenceKey || sealed.isEmpty()) {
        co_return Failure{.kind = Failure::Kind::DeviceKey, .message = {}, .data = {}};
    }
    const ClientHello hello = ThisDevice::hello();
    const Outcome<RunnerConnection::Pairing> pairing = co_await RunnerConnection::pair(code, ThisDevice::name(), *key, *presenceKey, hello);
    if (!pairing.succeeded()) {
        co_return pairing.failure();
    }
    const DeviceCredential credential{.runner = pairing.value().runner, .key = *key, .sealedPresenceKey = sealed};
    const RunnerConnection::Ptr connection = pairing.value().connection;

    // Pairing again with a runner, such as after its key changed, replaces it.
    const auto isReplaced = [&credential](const Paired& old) {
        return old.credential.runner.pin == credential.runner.pin ||
               old.link->name().compare(credential.runner.name, Qt::CaseInsensitive) == 0;
    };
    const RunnerLink::Ptr link = RunnerLink::paired(credential);
    QList<Paired> kept = m_paired;
    kept.removeIf(isReplaced);
    kept.append({.credential = credential, .link = link});
    const bool isSaved = co_await save(kept);
    if (!isSaved) {
        // Otherwise the runner keeps a device nobody has the key of.
        const QJsonObject params{{QStringLiteral("deviceId"), credential.runner.deviceId}};
        co_await connection->call(QStringLiteral("devices/revoke"), params);
        connection->close();
        co_return Failure{.kind = Failure::Kind::Keyring, .message = {}, .data = {}};
    }
    for (const Paired& old : std::as_const(m_paired)) {
        if (isReplaced(old)) {
            old.link->stop();
            if (old.credential.runner.pin == credential.runner.pin) {
                // Otherwise the runner keeps listing the device this one was.
                const QJsonObject params{{QStringLiteral("deviceId"), old.credential.runner.deviceId}};
                connection->call(QStringLiteral("devices/revoke"), params);
            }
        }
    }
    m_paired = kept;
    qCInfo(lcRunners) << "Paired with a runner";
    link->setAtComputer(m_isAtComputer);
    link->start(connection);
    emit linksChanged();
    co_return link.get();
}

void RunnersStore::forget(const QString& linkId) {
    forgetPaired(linkId);
}

QCoro::Task<> RunnersStore::forgetPaired(QString linkId) {
    const auto isForgotten = [&linkId](const Paired& paired) { return paired.link->linkId() == linkId; };
    const auto found = std::ranges::find_if(m_paired, isForgotten);
    if (found == m_paired.end()) {
        co_return;
    }
    // A copy, since the list can change while the runner answers.
    const Paired forgotten{.credential = found->credential, .link = found->link};
    if (const RunnerConnection::Ptr connection = forgotten.link->connection()) {
        const QJsonObject params{{QStringLiteral("deviceId"), forgotten.credential.runner.deviceId}};
        co_await connection->call(QStringLiteral("devices/revoke"), params);
    }
    forgotten.link->stop();
    m_paired.removeIf(isForgotten);
    emit linksChanged();
    const bool isSaved = co_await save(m_paired);
    qCInfo(lcRunners) << "Forgot a runner" << (isSaved ? "" : "but couldn't remove it from the keyring");
}

void RunnersStore::setAtComputer(bool isAtComputer) {
    m_isAtComputer = isAtComputer;
    for (RunnerLink* link : links()) {
        link->setAtComputer(isAtComputer);
    }
}

QList<RunnerLink*> RunnersStore::links() const {
    QList<RunnerLink*> links{m_local.get()};
    for (const Paired& paired : m_paired) {
        links.append(paired.link.get());
    }
    return links;
}

QString RunnersStore::pairedNames() const {
    QStringList names;
    for (const Paired& paired : m_paired) {
        names.append(paired.link->name());
    }
    return names.join(QStringLiteral(", "));
}

int RunnersStore::chosenIndex() const {
    const QList<RunnerLink*> all = links();
    const auto found = std::ranges::find(all, m_chosenId, &RunnerLink::linkId);
    return found == all.end() ? 0 : static_cast<int>(found - all.begin());
}

RunnerLink* RunnersStore::chosen() const {
    return links().at(chosenIndex());
}

void RunnersStore::chooseAt(int index) {
    const QList<RunnerLink*> all = links();
    if (index >= 0 && index < all.size()) {
        choose(all.at(index)->linkId());
    }
}

void RunnersStore::choose(const QString& linkId) {
    if (linkId != m_chosenId) {
        m_chosenId = linkId;
        emit chosenChanged();
    }
}
