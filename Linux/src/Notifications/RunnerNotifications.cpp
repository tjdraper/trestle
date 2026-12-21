#include "Notifications/RunnerNotifications.h"

#include "Runners/FailureText.h"

#include <QCoro/QCoroFuture>
#include <QPointer>
#include <QQmlEngine>

#include <utility>

namespace {

Failure closed() {
    return Failure{.kind = Failure::Kind::Closed, .message = {}, .data = {}};
}

} // namespace

RunnerNotifications::RunnerNotifications(Connection connection, QObject* parent) : QObject(parent), m_connection(std::move(connection)) {
    QQmlEngine::setObjectOwnership(this, QQmlEngine::CppOwnership);
}

QFuture<RunnerConnection::Answer> RunnerNotifications::load(const RunnerConnection::Ptr& connection) {
    return connection->call(QStringLiteral("notifications/get"), {}, [this](const RunnerConnection::Answer& answer) { apply(answer); });
}

void RunnerNotifications::reload() {
    if (const RunnerConnection::Ptr connection = m_connection()) {
        load(connection);
    }
}

void RunnerNotifications::apply(const RunnerConnection::Answer& answer) {
    if (answer.succeeded()) {
        if (const auto read = DeviceNotifications::read(answer.value())) {
            m_current = read;
            m_isTooOld = false;
            emit changed();
        }
    } else if (answer.failure().isRefusal(ErrorCode::methodNotFound)) {
        m_current.reset();
        m_isTooOld = true;
        emit changed();
    }
    // Any other failure is a connection that dropped, and the next one asks again.
}

void RunnerNotifications::choose(bool needsYou, bool finished) {
    NotificationChoices chosen = choices();
    chosen.needsYou = needsYou;
    chosen.finished = finished;
    askToChoose(chosen);
}

QCoro::Task<> RunnerNotifications::askToChoose(NotificationChoices chosen) {
    const QPointer<RunnerNotifications> self = this;
    const NotificationChoices before = choices();
    const QJsonObject params = chosen.updateFrom(before);
    if (params.isEmpty() || !m_current) {
        co_return;
    }
    // Shown as chosen at once, and put back if the runner refuses.
    m_current->choices = chosen;
    m_failure.clear();
    emit changed();
    const std::optional<Failure> failure = co_await ask(QStringLiteral("notifications/update"), params);
    if (self.isNull() || !failure) {
        co_return;
    }
    if (m_current) {
        m_current->choices = before;
    }
    m_failure = describeFailure(*failure);
    emit changed();
}

QCoro::Task<std::optional<Failure>> RunnerNotifications::setKey(QString key, QString keyId, QString teamId) {
    const QJsonObject params{{QStringLiteral("keyId"), keyId}, {QStringLiteral("teamId"), teamId}, {QStringLiteral("key"), key}};
    co_return co_await ask(QStringLiteral("notifications/setKey"), params);
}

QCoro::Task<std::optional<Failure>> RunnerNotifications::removeKey() {
    co_return co_await ask(QStringLiteral("notifications/removeKey"), {});
}

QCoro::Task<std::optional<Failure>> RunnerNotifications::ask(QString method, QJsonObject params) {
    const QPointer<RunnerNotifications> self = this;
    const RunnerConnection::Ptr connection = m_connection();
    if (!connection) {
        co_return closed();
    }
    const RunnerConnection::Answer answer = co_await connection->call(method, params);
    if (self.isNull()) {
        co_return std::nullopt;
    }
    if (!answer.succeeded()) {
        co_return answer.failure();
    }
    apply(answer);
    co_return std::nullopt;
}
