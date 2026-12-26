#include "Runners/RunnerLink.h"

#include "Pairing/DeviceKeyring.h"
#include "Runners/FailureText.h"
#include "Runners/ThisDevice.h"

#include <QCoro/QCoroFuture>
#include <QCoro/QCoroSignal>
#include <QCoro/QCoroTimer>
#include <QJsonArray>
#include <QLoggingCategory>
#include <QQmlEngine>

#include <algorithm>
#include <utility>

namespace {

Q_LOGGING_CATEGORY(lcRunners, "trestle.runners")

using namespace std::chrono_literals;

constexpr std::chrono::milliseconds firstDelay = 1s;
constexpr std::chrono::milliseconds longestDelay = 30s;

QCoro::Task<Outcome<RunnerConnection::Ptr>> connectLocally() {
    const NetworkTransport::Connected transport = co_await NetworkTransport::local(ThisDevice::localRunnerSocket());
    if (!transport.succeeded()) {
        co_return transport.failure();
    }
    const ClientHello hello = ThisDevice::hello();
    co_return co_await RunnerConnection::open(transport.value(), hello);
}

// Refusals are for good, unlike a runner that's only away.
bool allowsReconnecting(const QString& closingReason) {
    return closingReason != u"revoked" && closingReason != u"runnersNotAllowed";
}

} // namespace

RunnerLink::RunnerLink(QString linkId, QString name, bool isLocal, Connect connect)
    : m_linkId(std::move(linkId)), m_name(std::move(name)), m_isLocal(isLocal), m_connect(std::move(connect)),
      m_notifications([this] { return connection(); }), m_lineForms([this] { return connection(); },
                                                                    [this](const QString& lineId) {
                                                                        const std::optional<Line> found = line(lineId);
                                                                        return found ? found->name : lineId;
                                                                    }) {
    QQmlEngine::setObjectOwnership(this, QQmlEngine::CppOwnership);
}

RunnerLink::Ptr RunnerLink::make(const QString& linkId, const QString& name, bool isLocal, Connect connect,
                                 std::optional<Presence> presence) {
    // Deleted from the event loop, since the last reference can go inside one of its own signals.
    const Ptr link(new RunnerLink(linkId, name, isLocal, std::move(connect)), [](RunnerLink* made) { made->deleteLater(); });
    link->m_presence = std::move(presence);
    return link;
}

RunnerLink::Ptr RunnerLink::local() {
    return make(QStringLiteral("local"), ThisDevice::name(), true, [] { return connectLocally(); });
}

RunnerLink::Ptr RunnerLink::paired(const DeviceCredential& credential) {
    std::optional<Presence> presence;
    if (!credential.sealedPresenceKey.isEmpty()) {
        presence = Presence{.runner = credential.runner, .sealedKey = credential.sealedPresenceKey};
    }
    return make(
        idFor(credential.runner.pin), credential.runner.name, false,
        [credential] { return RunnerConnection::connectTo(credential.runner, credential.key, ThisDevice::hello()); }, presence);
}

QString RunnerLink::idFor(const QByteArray& pin) {
    return QString::fromLatin1(pin.toBase64());
}

void RunnerLink::start(const RunnerConnection::Ptr& adopted) {
    keepConnected(adopted);
}

void RunnerLink::stop() {
    ++m_attempt;
    if (const RunnerConnection::Ptr connection = std::exchange(m_connection, nullptr)) {
        connection->close();
    }
}

void RunnerLink::reconnect() {
    stop();
    setStatus(Status::Connecting);
    start();
}

QCoro::Task<> RunnerLink::keepConnected(RunnerConnection::Ptr adopted) {
    // Keeps the link until this ends, which it does soon after `stop`.
    const Ptr self = shared_from_this();
    const int attempt = ++m_attempt;
    std::chrono::milliseconds delay = firstDelay;
    RunnerConnection::Ptr connection = std::move(adopted);
    while (attempt == m_attempt) {
        // A runner that keeps failing the same way keeps its status between attempts, so what the
        // app shows about it doesn't flicker.
        if (m_status != Status::Unreachable && m_status != Status::Incompatible) {
            setStatus(Status::Connecting);
        }
        std::optional<Failure> failure;
        if (!connection) {
            const Outcome<RunnerConnection::Ptr> connected = co_await m_connect();
            if (connected.succeeded()) {
                connection = connected.value();
            } else {
                failure = connected.failure();
            }
        }
        if (connection) {
            if (attempt != m_attempt) {
                connection->close();
                co_return;
            }
            failure = co_await follow(connection);
            connection->disconnect(this);
            connection->close();
        }
        if (attempt != m_attempt) {
            co_return;
        }
        const bool wasConnected = isConnected();
        const QString reason = connection ? connection->closingReason() : QString();
        connection = nullptr;
        m_connection = nullptr;
        dropLogin();
        if (!allowsReconnecting(reason)) {
            qCInfo(lcRunners) << "A runner refused this device:" << (reason == u"revoked" ? "revoked" : "runners not allowed");
            setStatus(Status::Refused,
                      reason == u"revoked" ? tr("This runner revoked this device.") : tr("This runner no longer lets runners connect."));
            co_return;
        }
        fail(failure.value_or(Failure{.kind = Failure::Kind::Closed, .message = {}, .data = {}}));
        if (m_status == Status::Refused) {
            co_return;
        }
        if (wasConnected) {
            delay = firstDelay;
        }
        co_await QCoro::sleepFor(delay);
        delay = std::min(delay * 2, longestDelay);
    }
}

QCoro::Task<std::optional<Failure>> RunnerLink::follow(RunnerConnection::Ptr connection) {
    const Ptr self = shared_from_this();
    m_connection = connection;
    if (!connection->runnerName().isEmpty()) {
        m_name = connection->runnerName();
        m_version = connection->runnerVersion();
        emit statusChanged();
    }
    if (m_isLocal) {
        m_localPin = connection->runnerKeyHash();
    }
    connect(connection.get(), &RunnerConnection::notified, this, &RunnerLink::receive);
    for (const QFuture<RunnerConnection::Answer>& loading : {loadLines(connection), loadSettings(connection), loadDevices(connection)}) {
        const RunnerConnection::Answer loaded = co_await loading;
        if (!loaded.succeeded()) {
            co_return loaded.failure();
        }
    }
    sendAtComputer();
    // A runner older than notifications refuses it, which leaves the rest working.
    m_notifications.load(connection);
    m_lineForms.load(connection);
    loadRunnerStatus(connection);
    const std::optional<Failure> unlisted = co_await m_sessions.load(connection);
    if (unlisted) {
        co_return unlisted;
    }
    if (connection->isClosed()) {
        co_return std::nullopt;
    }
    setStatus(Status::Connected);
    qCInfo(lcRunners) << "Connected to a runner," << (m_isLocal ? "on this computer" : "paired");
    co_await qCoro(connection.get(), &RunnerConnection::closed);
    co_return std::nullopt;
}

void RunnerLink::setAtComputer(bool isAtComputer) {
    if (isAtComputer != m_isAtComputer) {
        m_isAtComputer = isAtComputer;
        sendAtComputer();
    }
}

void RunnerLink::sendAtComputer() {
    // An older runner refuses it, and pushes as if nobody were here.
    if (m_connection) {
        m_connection->call(QStringLiteral("notifications/setAtComputer"), {{QStringLiteral("atComputer"), m_isAtComputer}});
    }
}

QCoro::Task<bool> RunnerLink::shouldShowAlert(bool needsYou, QString sessionId) {
    const Ptr self = shared_from_this();
    if (!m_connection) {
        co_return true;
    }
    QJsonObject params{{QStringLiteral("kind"), needsYou ? QStringLiteral("needsYou") : QStringLiteral("finished")}};
    if (!sessionId.isEmpty()) {
        params.insert(QStringLiteral("sessionId"), sessionId);
    }
    const RunnerConnection::Answer answer = co_await m_connection->call(QStringLiteral("notifications/shouldShow"), params);
    co_return !answer.succeeded() || answer.value().value(u"show").toBool(true);
}

QFuture<RunnerConnection::Answer> RunnerLink::loadLines(const RunnerConnection::Ptr& connection) {
    return connection->call(QStringLiteral("lines/list"), {}, [this](const RunnerConnection::Answer& answer) {
        if (!answer.succeeded()) {
            return;
        }
        m_lines.clear();
        for (const auto& value : answer.value().value(u"lines").toArray()) {
            if (const std::optional<Line> line = Line::read(value.toObject())) {
                m_lines.append(*line);
            }
        }
        emit linesChanged();
    });
}

QFuture<RunnerConnection::Answer> RunnerLink::loadSettings(const RunnerConnection::Ptr& connection) {
    return connection->call(QStringLiteral("settings/get"), {}, [this](const RunnerConnection::Answer& answer) {
        if (answer.succeeded()) {
            m_settings = RunnerSettings::read(answer.value().value(u"settings").toObject());
            emit settingsChanged();
        }
    });
}

QFuture<RunnerConnection::Answer> RunnerLink::loadDevices(const RunnerConnection::Ptr& connection) {
    return connection->call(QStringLiteral("devices/list"), {}, [this](const RunnerConnection::Answer& answer) {
        if (!answer.succeeded()) {
            return;
        }
        m_devices.clear();
        for (const auto& value : answer.value().value(u"devices").toArray()) {
            if (const std::optional<Device> device = Device::read(value.toObject())) {
                m_devices.append(*device);
            }
        }
        emit devicesChanged();
    });
}

void RunnerLink::loadRunnerStatus(const RunnerConnection::Ptr& connection) {
    // Only notices read it, so a runner that doesn't answer leaves the rest working.
    connection->call(QStringLiteral("runner/status"), {}, [this](const RunnerConnection::Answer& answer) {
        if (answer.succeeded()) {
            m_runnerStatus = RunnerStatus::read(answer.value().value(u"runner").toObject());
            emit runnerStatusChanged();
        }
    });
}

void RunnerLink::receive(const RunnerNotification::Any& notification) {
    if (const auto* line = std::get_if<RunnerNotification::LineChanged>(&notification)) {
        const auto known = std::ranges::find(m_lines, line->line.lineId, &Line::lineId);
        if (known != m_lines.end()) {
            *known = line->line;
        } else {
            m_lines.append(line->line);
        }
        emit linesChanged();
    } else if (const auto* settings = std::get_if<RunnerNotification::SettingsChanged>(&notification)) {
        m_settings = settings->settings;
        emit settingsChanged();
    } else if (const auto* runner = std::get_if<RunnerNotification::RunnerChanged>(&notification)) {
        m_runnerStatus = runner->runner;
        emit runnerStatusChanged();
    } else if (const auto* prompt = std::get_if<LoginPrompt>(&notification)) {
        if (m_login != nullptr) {
            m_login->receive(*prompt);
        }
    } else if (const auto* finished = std::get_if<LoginFinished>(&notification)) {
        if (m_login != nullptr) {
            m_login->finish(*finished);
        }
    } else if (const auto* paired = std::get_if<RunnerNotification::PairingCompleted>(&notification)) {
        emit devicePaired(paired->pairingId, paired->device.name);
        loadDevices(m_connection);
    } else if (std::holds_alternative<RunnerNotification::LineFormAsked>(notification) ||
               std::holds_alternative<RunnerNotification::LineFormResolved>(notification)) {
        m_lineForms.receive(notification);
    } else {
        m_sessions.receive(notification, m_connection);
    }
    emit notified(notification);
}

void RunnerLink::recheckLines() {
    if (isConnected()) {
        loadLines(m_connection);
    }
}

void RunnerLink::updateHarness(const QString& lineId) {
    if (isConnected() && !m_updating.contains(lineId)) {
        askForHarnessUpdate(lineId);
    }
}

QCoro::Task<> RunnerLink::askForHarnessUpdate(QString lineId) {
    const Ptr self = shared_from_this();
    m_updateFailures.remove(lineId);
    m_updating.insert(lineId);
    emit linesChanged();
    const QJsonObject params{{QStringLiteral("lineId"), lineId}, {QStringLiteral("byPerson"), true}};
    // The line's new version comes in `line/changed`.
    const RunnerConnection::Answer answer = co_await m_connection->call(QStringLiteral("line/harness/update"), params);
    m_updating.remove(lineId);
    if (!answer.succeeded()) {
        const QString output = answer.failure().data.toObject().value(u"output").toString();
        const bool hasOutput = answer.failure().isRefusal(ErrorCode::harnessUpdateFailed) && !output.isEmpty();
        m_updateFailures.insert(lineId, hasOutput ? tr("It didn’t update. It said: %1").arg(output) : describeFailure(answer.failure()));
    }
    emit linesChanged();
}

void RunnerLink::startLogin(const QString& lineId) {
    if (isConnected()) {
        askForLogin(lineId);
    }
}

QCoro::Task<> RunnerLink::askForLogin(QString lineId) {
    const Ptr self = shared_from_this();
    const auto line = std::ranges::find(m_lines, lineId, &Line::lineId);
    if (line == m_lines.end()) {
        co_return;
    }
    dropLogin();
    m_loginFailure.clear();
    const QPointer<LineLogin> login = new LineLogin(line->name, m_name, this);
    QQmlEngine::setObjectOwnership(login, QQmlEngine::CppOwnership);
    m_login = login;
    m_loginLineId = lineId;
    emit loginChanged();
    const RunnerConnection::Ptr connection = m_connection;
    const QJsonObject params{{QStringLiteral("lineId"), lineId}};
    const RunnerConnection::Answer answer = co_await connection->call(QStringLiteral("line/login/start"), params);
    const QString loginId = answer.succeeded() ? answer.value().value(u"loginId").toString() : QString();
    if (login.isNull() || m_login != login) {
        // Cancelled before the runner answered.
        if (!loginId.isEmpty()) {
            connection->call(QStringLiteral("line/login/cancel"), {{QStringLiteral("loginId"), loginId}});
        }
        co_return;
    }
    if (!answer.succeeded()) {
        dropLogin();
        m_loginFailure = describeFailure(answer.failure());
        emit loginChanged();
        co_return;
    }
    login->begin(loginId);
}

void RunnerLink::sendLoginInput(const QString& text) {
    if (isConnected() && m_login != nullptr && !text.trimmed().isEmpty()) {
        passLoginInput(text.trimmed());
    }
}

QCoro::Task<> RunnerLink::passLoginInput(QString text) {
    const Ptr self = shared_from_this();
    const QPointer<LineLogin> login = m_login;
    const QJsonObject params{{QStringLiteral("loginId"), login->loginId()}, {QStringLiteral("text"), text}};
    const RunnerConnection::Answer answer = co_await m_connection->call(QStringLiteral("line/login/input"), params);
    if (!answer.succeeded() && !login.isNull()) {
        login->fail(describeFailure(answer.failure()));
    }
}

void RunnerLink::endLogin() {
    if (m_login == nullptr) {
        return;
    }
    if (isConnected() && m_login->state() == LineLogin::State::Running && !m_login->loginId().isEmpty()) {
        m_connection->call(QStringLiteral("line/login/cancel"), {{QStringLiteral("loginId"), m_login->loginId()}});
    }
    dropLogin();
}

void RunnerLink::dropLogin() {
    if (LineLogin* login = std::exchange(m_login, nullptr)) {
        login->deleteLater();
        emit loginChanged();
    }
}

void RunnerLink::revoke(const QString& deviceId) {
    if (isConnected()) {
        askToRevoke(deviceId);
    }
}

QCoro::Task<> RunnerLink::askToRevoke(QString deviceId) {
    const Ptr self = shared_from_this();
    const QJsonObject params{{QStringLiteral("deviceId"), deviceId}};
    const RunnerConnection::Answer answer = co_await m_connection->call(QStringLiteral("devices/revoke"), params);
    m_devicesFailure = answer.succeeded() ? QString() : describeFailure(answer.failure());
    if (answer.succeeded()) {
        m_devices.removeIf([&deviceId](const Device& device) { return device.deviceId == deviceId; });
    }
    emit devicesChanged();
}

QCoro::Task<std::optional<Failure>> RunnerLink::update(RunnerSettings changed) {
    const Ptr self = shared_from_this();
    if (!isConnected() || !m_settings) {
        co_return Failure{.kind = Failure::Kind::Closed, .message = {}, .data = {}};
    }
    const QJsonObject params = changed.updateFrom(*m_settings);
    if (params.isEmpty()) {
        co_return std::nullopt;
    }
    const RunnerConnection::Answer answer = co_await m_connection->call(QStringLiteral("settings/update"), params);
    if (!answer.succeeded()) {
        co_return answer.failure();
    }
    if (const auto settings = RunnerSettings::read(answer.value().value(u"settings").toObject())) {
        m_settings = settings;
        emit settingsChanged();
    }
    co_return std::nullopt;
}

QCoro::Task<std::optional<Failure>> RunnerLink::ask(QString method, QJsonObject params) {
    const Ptr self = shared_from_this();
    if (!isConnected()) {
        co_return Failure{.kind = Failure::Kind::Closed, .message = {}, .data = {}};
    }
    const RunnerConnection::Answer answer = co_await m_connection->call(method, params);
    co_return answer.succeeded() ? std::nullopt : std::optional(answer.failure());
}

QByteArray RunnerLink::pin() const {
    return m_isLocal ? m_localPin : QByteArray::fromBase64(m_linkId.toLatin1());
}

// What connecting to or following a runner failing means. A refusal isn't tried again.
void RunnerLink::fail(const Failure& failure) {
    if (failure.isRefusal(ErrorCode::signInFailed)) {
        setStatus(Status::Refused, tr("This runner doesn’t know this device anymore. Pair with it again."));
    } else if (failure.kind == Failure::Kind::WrongKey) {
        qCWarning(lcRunners) << "Refused a runner whose key changed";
        setStatus(Status::Refused, tr("This runner’s key changed, so it isn’t the runner you paired with. Pair with it again."));
    } else if (failure.kind == Failure::Kind::UnsupportedVersion) {
        qCWarning(lcRunners) << "A runner speaks another protocol version:" << failure.code;
        m_isRunnerNewer = failure.code > RunnerConnection::protocolVersion;
        setStatus(Status::Incompatible, incompatibilityText(m_isRunnerNewer));
    } else if (failure.isRefusal(ErrorCode::unsupportedVersion)) {
        // Only a runner newer than every version this app speaks refuses it.
        qCWarning(lcRunners) << "A runner refused this app's protocol version";
        m_isRunnerNewer = true;
        setStatus(Status::Incompatible, incompatibilityText(true));
    } else {
        if (m_status != Status::Unreachable) {
            qCInfo(lcRunners) << "A runner isn't reachable, failure kind" << static_cast<int>(failure.kind) << "code" << failure.code;
        }
        setStatus(Status::Unreachable);
    }
}

void RunnerLink::setStatus(Status status, const QString& detail) {
    if (status == m_status && detail == m_statusDetail) {
        return;
    }
    m_status = status;
    m_statusDetail = detail;
    emit statusChanged();
}

QString RunnerLink::incompatibilityText(bool runnerIsNewer) const {
    return runnerIsNewer ? tr("%1’s runner is newer than this copy of Trestle works with. Update Trestle here.").arg(m_name)
                         : tr("%1’s runner is older than this copy of Trestle works with. Update Trestle on %1.").arg(m_name);
}

QString RunnerLink::statusSummary() const {
    switch (m_status) {
    case Status::Connected:
        return tr("Connected");
    case Status::Connecting:
        return tr("Connecting…");
    case Status::Unreachable:
        return tr("Not reachable");
    case Status::Refused:
        return tr("Needs pairing again");
    case Status::Incompatible:
        return tr("Needs updating");
    }
    return {};
}

QString RunnerLink::statusDetail() const {
    switch (m_status) {
    case Status::Connected:
        return {};
    case Status::Connecting:
        return tr("Connecting to %1…").arg(m_name);
    case Status::Unreachable:
        return m_isLocal ? tr("The runner on this computer isn’t running.") : tr("%1 isn’t answering.").arg(m_name);
    case Status::Refused:
    case Status::Incompatible:
        break;
    }
    return m_statusDetail;
}

QList<LineRow> RunnerLink::lines() const {
    QList<LineRow> rows;
    for (const Line& line : m_lines) {
        rows.append(LineRow(line, m_updating.contains(line.lineId), m_updateFailures.value(line.lineId)));
    }
    return rows;
}

std::optional<Line> RunnerLink::line(const QString& lineId) const {
    const auto found = std::ranges::find(m_lines, lineId, &Line::lineId);
    return found == m_lines.end() ? std::nullopt : std::optional(*found);
}

QList<DeviceRow> RunnerLink::devices() const {
    const QDateTime now = QDateTime::currentDateTimeUtc();
    QList<DeviceRow> rows;
    for (const Device& device : m_devices) {
        rows.append(DeviceRow(device, now));
    }
    return rows;
}
