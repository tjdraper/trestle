#include "Pairing/PairDeviceForm.h"

#include "Pairing/PresenceKey.h"
#include "Protocol/JsonReading.h"
#include "Runners/FailureText.h"

#include <QClipboard>
#include <QCoro/QCoroFuture>
#include <QGuiApplication>
#include <QJsonObject>
#include <QtConcurrentRun>

#include <algorithm>

PairDeviceForm::PairDeviceForm(QObject* parent) : QObject(parent) {
    m_countdown.setInterval(std::chrono::seconds(1));
    connect(&m_countdown, &QTimer::timeout, this, [this] {
        if (secondsLeft() == 0) {
            m_countdown.stop();
        }
        emit changed();
    });
}

PairDeviceForm::~PairDeviceForm() {
    if (!isOpen() || !m_pairedName.isEmpty() || secondsLeft() == 0 || m_link.isNull()) {
        return;
    }
    if (const RunnerConnection::Ptr connection = m_link->connection()) {
        connection->call(QStringLiteral("pairing/close"), {{QStringLiteral("pairingId"), m_pairingId}});
    }
}

void PairDeviceForm::setLink(RunnerLink* link) {
    if (link == m_link) {
        return;
    }
    if (!m_link.isNull()) {
        m_link->disconnect(this);
    }
    m_link = link;
    if (link != nullptr) {
        connect(link, &RunnerLink::devicePaired, this, &PairDeviceForm::hearPaired);
        connect(link, &RunnerLink::settingsChanged, this, &PairDeviceForm::changed);
    }
    emit linkChanged();
    emit changed();
}

bool PairDeviceForm::allowsRunners() const {
    return !m_link.isNull() && m_link->settings() && m_link->settings()->allowRunners;
}

bool PairDeviceForm::listens() const {
    return !m_link.isNull() && m_link->settings() && !m_link->settings()->listenAddresses.isEmpty();
}

int PairDeviceForm::secondsLeft() const {
    return static_cast<int>(std::max<qint64>(0, QDateTime::currentDateTimeUtc().secsTo(m_expiresAt)));
}

void PairDeviceForm::open(const QString& password, bool forRunner) {
    if (!m_isOpening && !isOpen() && !password.isEmpty() && !m_link.isNull() && m_link->canOpenPairing()) {
        askForWindow(password, forRunner);
    }
}

QCoro::Task<> PairDeviceForm::askForWindow(QString password, bool forRunner) {
    const QPointer<PairDeviceForm> self(this);
    const RunnerConnection::Ptr connection = m_link->connection();
    if (!connection) {
        co_return;
    }
    m_isOpening = true;
    m_failure.clear();
    emit changed();
    const std::optional<RunnerLink::Presence> presence = m_link->presence();
    const Outcome<QJsonObject> proof = co_await prove(connection, presence, password);
    if (self.isNull()) {
        co_return;
    }
    if (!proof.succeeded()) {
        m_isOpening = false;
        m_failure = proof.failure().kind == Failure::Kind::Password
                        ? tr("That isn’t your account password. If you’ve changed it since pairing with this runner, pair with it again.")
                        : describeFailure(proof.failure());
        emit changed();
        co_return;
    }
    const QJsonObject params{
        {QStringLiteral("byPerson"), true}, {QStringLiteral("presence"), proof.value()}, {QStringLiteral("forRunner"), forRunner}};
    const RunnerConnection::Answer answer = co_await connection->call(QStringLiteral("pairing/open"), params);
    const QString pairingId = answer.succeeded() ? answer.value().value(u"pairingId").toString() : QString();
    if (self.isNull()) {
        // Closed before the runner answered, so nobody sees the code.
        if (!pairingId.isEmpty()) {
            connection->call(QStringLiteral("pairing/close"), {{QStringLiteral("pairingId"), pairingId}});
        }
        co_return;
    }
    m_isOpening = false;
    if (answer.succeeded()) {
        m_pairingId = pairingId;
        m_code = answer.value().value(u"code").toString();
        m_expiresAt = JsonReading::time(answer.value().value(u"expiresAt"));
        m_countdown.start();
        hearPaired(m_lastPairingId, m_lastDeviceName);
    } else {
        m_failure = describeFailure(answer.failure());
    }
    emit changed();
}

QCoro::Task<Outcome<QJsonObject>> PairDeviceForm::prove(RunnerConnection::Ptr connection, std::optional<RunnerLink::Presence> presence,
                                                        QString password) {
    if (!presence) {
        co_return QJsonObject{{QStringLiteral("kind"), QStringLiteral("password")}, {QStringLiteral("password"), password}};
    }
    const std::optional<DeviceKey> key = co_await QtConcurrent::run(PresenceKey::unseal, presence->sealedKey, password);
    if (!key) {
        co_return Failure{.kind = Failure::Kind::Password, .message = {}, .data = {}};
    }
    co_return co_await connection->presenceProof(presence->runner, *key);
}

void PairDeviceForm::copyCode() const {
    QGuiApplication::clipboard()->setText(m_code);
}

void PairDeviceForm::hearPaired(const QString& pairingId, const QString& deviceName) {
    m_lastPairingId = pairingId;
    m_lastDeviceName = deviceName;
    if (isOpen() && pairingId == m_pairingId) {
        m_pairedName = deviceName;
        m_countdown.stop();
        emit changed();
    }
}
