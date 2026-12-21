#pragma once

#include "Protocol/MessageTransport.h"
#include "Runners/RunnerLink.h"

#include <QDateTime>
#include <QJsonArray>
#include <QJsonDocument>
#include <QJsonObject>
#include <QList>

#include <functional>
#include <memory>
#include <optional>

// A runner in memory, on the other side of a link's connections.
class FakeRunner {
public:
    class Transport : public MessageTransport {
    public:
        explicit Transport(FakeRunner& runner) : m_runner(runner) {}

        void start() override {}
        void send(const QByteArray& message) override {
            const QJsonObject request = QJsonDocument::fromJson(message).object();
            m_runner.asked.append(request);
            const std::optional<QJsonObject> chosen = m_runner.answering ? m_runner.answering(request) : std::nullopt;
            QJsonObject answer = chosen ? *chosen : m_runner.answer(request.value(u"method").toString());
            if (answer.isEmpty()) {
                return;
            }
            answer.insert(u"id", request.value(u"id"));
            deliver(answer);
        }
        void close() override {
            if (!m_isClosed) {
                m_isClosed = true;
                emit closed();
            }
        }
        // From the event loop, as a socket's would come.
        void deliver(const QJsonObject& message) {
            QMetaObject::invokeMethod(
                this, [this, message] { emit received({QJsonDocument(message).toJson(QJsonDocument::Compact)}); }, Qt::QueuedConnection);
        }

    private:
        FakeRunner& m_runner;
        bool m_isClosed = false;
    };

    // Every request, in order.
    QList<QJsonObject> asked;
    // Answers that replace the ones below, by method, each with a `result` or an `error`. An empty
    // one leaves the request waiting.
    QHash<QString, QJsonObject> answers;
    // Answers ahead of those, when it has one, for an answer that depends on what's asked.
    std::function<std::optional<QJsonObject>(const QJsonObject&)> answering;
    // What connecting fails with, while it does.
    std::optional<Failure> away;
    int connections = 0;
    std::shared_ptr<Transport> transport;

    [[nodiscard]] RunnerLink::Ptr link(bool isLocal) {
        return RunnerLink::make(QStringLiteral("fake"), QStringLiteral("Clu"), isLocal, [this] { return connect(); });
    }

    void notify(const QString& method, const QJsonObject& params) const {
        transport->deliver({{QStringLiteral("method"), method}, {QStringLiteral("params"), params}});
    }

    [[nodiscard]] QList<QJsonObject> paramsOf(const QString& method) const {
        QList<QJsonObject> found;
        for (const QJsonObject& request : asked) {
            if (request.value(u"method").toString() == method) {
                found.append(request.value(u"params").toObject());
            }
        }
        return found;
    }

    [[nodiscard]] static QJsonObject result(const QJsonObject& value) { return {{QStringLiteral("result"), value}}; }
    [[nodiscard]] static QJsonObject error(int code, const QString& message, const QJsonObject& data = {}) {
        return {{QStringLiteral("error"),
                 QJsonObject{{QStringLiteral("code"), code}, {QStringLiteral("message"), message}, {QStringLiteral("data"), data}}}};
    }
    [[nodiscard]] static QJsonObject line(const QString& login, const QJsonObject& harness = {},
                                          const QString& state = QStringLiteral("running")) {
        return {{QStringLiteral("lineId"), QStringLiteral("claude")},
                {QStringLiteral("name"), QStringLiteral("Claude")},
                {QStringLiteral("state"), state},
                {QStringLiteral("harness"), harness},
                {QStringLiteral("login"), QJsonObject{{QStringLiteral("state"), login}}}};
    }
    [[nodiscard]] static QJsonObject settings(const QStringList& addresses = {}) {
        return {{QStringLiteral("settings"), QJsonObject{{QStringLiteral("allowRunners"), false},
                                                         {QStringLiteral("closeIdleSessionsAfter"), 600},
                                                         {QStringLiteral("listenAddresses"), QJsonArray::fromStringList(addresses)},
                                                         {QStringLiteral("listenPort"), 4485}}}};
    }

    // What `notifications/get` answers, with no push key.
    [[nodiscard]] static QJsonObject notifications(bool needsYou = true, bool finished = true, const QString& keyId = {}) {
        return {{QStringLiteral("notifications"), QJsonObject{{QStringLiteral("needsYou"), needsYou},
                                                              {QStringLiteral("finished"), finished},
                                                              {QStringLiteral("buildExpiry"), true}}},
                {QStringLiteral("push"), QJsonObject{{QStringLiteral("keyId"), keyId.isEmpty() ? QJsonValue() : QJsonValue(keyId)},
                                                     {QStringLiteral("registered"), false}}}};
    }

    // A session as `sessions/list` gives it, with `fields` in place of its own.
    [[nodiscard]] static QJsonObject session(const QString& id, const QJsonObject& fields = {}) {
        QJsonObject session{{QStringLiteral("sessionId"), QString(QStringLiteral("claude:") + id)},
                            {QStringLiteral("lineId"), QStringLiteral("claude")},
                            {QStringLiteral("projectId"), QStringLiteral("p_1")},
                            {QStringLiteral("cwd"), QStringLiteral("/home/someone/notes")},
                            {QStringLiteral("title"), id},
                            {QStringLiteral("updatedAt"), QDateTime::currentDateTimeUtc().toString(Qt::ISODate)},
                            {QStringLiteral("state"), QStringLiteral("idle")}};
        for (auto field = fields.begin(); field != fields.end(); ++field) {
            session.insert(field.key(), field.value());
        }
        return session;
    }
    [[nodiscard]] static QJsonObject project(const QString& id, bool favorite = false) {
        return {{QStringLiteral("projectId"), id},
                {QStringLiteral("path"), QString(QStringLiteral("/home/someone/") + id)},
                {QStringLiteral("name"), id},
                {QStringLiteral("favorite"), favorite}};
    }
    void lists(const QJsonArray& sessions, const QJsonArray& projects = {project(QStringLiteral("p_1"))}) {
        answers.insert(QStringLiteral("sessions/list"), result({{QStringLiteral("sessions"), sessions}}));
        answers.insert(QStringLiteral("projects/list"), result({{QStringLiteral("projects"), projects}}));
    }

private:
    QCoro::Task<Outcome<RunnerConnection::Ptr>> connect() {
        ++connections;
        if (away) {
            co_return *away;
        }
        transport = std::make_shared<Transport>(*this);
        const ClientHello hello{.name = QStringLiteral("Trestle"), .version = QStringLiteral("0.1.0"), .platform = QStringLiteral("Linux")};
        co_return co_await RunnerConnection::open(transport, hello);
    }

    [[nodiscard]] QJsonObject answer(const QString& method) const {
        if (answers.contains(method)) {
            return answers.value(method);
        }
        if (method == u"hello") {
            return result({{QStringLiteral("protocolVersion"), 1},
                           {QStringLiteral("signedIn"), true},
                           {QStringLiteral("runner"), QJsonObject{{QStringLiteral("name"), QStringLiteral("Clu")},
                                                                  {QStringLiteral("version"), QStringLiteral("1.0")}}}});
        }
        if (method == u"lines/list") {
            return result({{QStringLiteral("lines"), QJsonArray{line(QStringLiteral("authenticated"))}}});
        }
        if (method == u"settings/get") {
            return result(settings());
        }
        if (method == u"notifications/get") {
            return result(notifications());
        }
        if (method == u"devices/list") {
            return result({{QStringLiteral("devices"), QJsonArray()}});
        }
        return result({});
    }
};
