#pragma once

#include "../Runners/EmptyKeyring.h"
#include "../Runners/FakeRunner.h"
#include "Session/SessionFollower.h"

#include <QtTest>

#include <algorithm>
#include <functional>

// A runner holding a session of 100 events, each with a message of its own, which it sends in pieces of
// 20. A person's prompt starts every tenth.
class LongSession {
public:
    static constexpr int count = 100;

    explicit LongSession(bool sendsPieces = true) {
        const QJsonArray features = sendsPieces ? QJsonArray{QStringLiteral("pieces")} : QJsonArray();
        runner.answers.insert(QStringLiteral("hello"), FakeRunner::result({{QStringLiteral("protocolVersion"), 1},
                                                                           {QStringLiteral("signedIn"), true},
                                                                           {QStringLiteral("features"), features}}));
        runner.lists({FakeRunner::session(QStringLiteral("long"))});
        runner.answering = [this](const QJsonObject& request) { return answer(request); };
        runners = std::make_unique<RunnersStore>(keyring, runner.link(true));
    }

    // Connects, and follows the session until its end has arrived.
    [[nodiscard]] bool open() {
        runners->start();
        follower = std::make_unique<SessionFollower>(*runners, SessionReference{.runnerId = QStringLiteral("fake"), .sessionId = id()});
        return QTest::qWaitFor([this] { return follower->isCaughtUp(); });
    }

    [[nodiscard]] static QString id() { return QStringLiteral("claude:long"); }
    [[nodiscard]] static QString position(int number) { return QStringLiteral("s1:%1").arg(number); }
    [[nodiscard]] static QJsonObject params(int number) {
        const QString kind = number % 10 == 1 ? QStringLiteral("user_message_chunk") : QStringLiteral("agent_message_chunk");
        return {{QStringLiteral("sessionId"), id()},
                {QStringLiteral("position"), position(number)},
                {QStringLiteral("update"),
                 QJsonObject{{QStringLiteral("sessionUpdate"), kind}, {QStringLiteral("messageId"), QStringLiteral("m_%1").arg(number)}}}};
    }
    [[nodiscard]] static QList<int> numbers(const QList<TranscriptEvent>& events) {
        QList<int> found;
        for (const TranscriptEvent& event : events) {
            found.append(event.value(u"params").toObject().value(u"position").toString().section(u':', 1).toInt());
        }
        return found;
    }
    [[nodiscard]] static QList<int> range(int first, int last) {
        QList<int> numbers;
        for (int number = first; number <= last; ++number) {
            numbers.append(number);
        }
        return numbers;
    }
    // The methods asked for pieces and images, in order.
    [[nodiscard]] QList<QJsonObject> pieces() const {
        QList<QJsonObject> asked = runner.asked;
        asked.removeIf([](const QJsonObject& request) {
            const QString method = request.value(u"method").toString();
            return method != u"session/earlier" && method != u"session/part" && method != u"session/image";
        });
        return asked;
    }

    EmptyKeyring keyring{};
    FakeRunner runner;
    std::unique_ptr<RunnersStore> runners;
    std::unique_ptr<SessionFollower> follower;
    // Sent with the answer to opening it.
    QJsonArray standing;
    // Once it's open in its line.
    QJsonObject acp;
    // Leaves the earlier pieces unanswered.
    bool holdsEarlier = false;

private:
    // What's still to be sent goes with the session, since a connection can outlast it.
    QObject sending;

    [[nodiscard]] static QJsonArray events(int first, int last) {
        QJsonArray events;
        for (int number = first; number <= last; ++number) {
            events.append(
                QJsonObject{{QStringLiteral("method"), QStringLiteral("session/event")}, {QStringLiteral("params"), params(number)}});
        }
        return events;
    }

    [[nodiscard]] static int numberOf(const QJsonValue& position) { return position.toString().section(u':', 1).toInt(); }

    [[nodiscard]] std::optional<QJsonObject> answer(const QJsonObject& request) {
        const QString method = request.value(u"method").toString();
        const QJsonObject asked = request.value(u"params").toObject();
        constexpr int size = 20;
        if (method == u"session/open") {
            const bool isWhole = !asked.contains(u"tail");
            const int first = isWhole ? 1 : count - 9;
            QMetaObject::invokeMethod(
                &sending,
                [this, first] {
                    for (int number = first; number <= count; ++number) {
                        runner.notify(QStringLiteral("session/event"), params(number));
                    }
                    runner.notify(QStringLiteral("session/caughtUp"), {{QStringLiteral("sessionId"), id()}});
                },
                Qt::QueuedConnection);
            const QJsonValue options = asked.value(u"readOnly").toBool() ? QJsonValue() : QJsonValue(acp);
            return FakeRunner::result({{QStringLiteral("replay"), QStringLiteral("full")},
                                       {QStringLiteral("acp"), options},
                                       {QStringLiteral("session"), FakeRunner::session(QStringLiteral("long"))},
                                       {QStringLiteral("earlier"), isWhole ? QJsonValue() : position(first)},
                                       {QStringLiteral("standing"), standing}});
        }
        if (method == u"session/earlier" && holdsEarlier) {
            return QJsonObject();
        }
        if (method == u"session/earlier") {
            const int last = numberOf(asked.value(u"before")) - 1;
            const int after = numberOf(asked.value(u"after"));
            const int first = std::max(after + 1, last - size + 1);
            const bool isDone = first == after + 1;
            return FakeRunner::result(
                {{QStringLiteral("events"), events(first, last)}, {QStringLiteral("earlier"), isDone ? QJsonValue() : position(first)}});
        }
        if (method == u"session/part") {
            const int message = asked.value(u"messageId").toString(QStringLiteral("m_1")).sliced(2).toInt();
            if (message >= numberOf(asked.value(u"before"))) {
                return FakeRunner::error(1010, QStringLiteral("There’s no such message."),
                                         {{QStringLiteral("kind"), QStringLiteral("message")}});
            }
            const int first = std::max(1, message - 2);
            return FakeRunner::result({{QStringLiteral("events"), events(first, first + size - 1)},
                                       {QStringLiteral("earlier"), first == 1 ? QJsonValue() : position(first)},
                                       {QStringLiteral("reachesBefore"), false}});
        }
        if (method == u"session/image") {
            if (asked.value(u"imageId").toString() != u"held") {
                return FakeRunner::error(1010, QStringLiteral("There’s no such image."));
            }
            const QByteArray image = QByteArrayLiteral("image bytes");
            const QByteArray part = image.mid(asked.value(u"offset").toInt(), 6);
            return FakeRunner::result(
                {{QStringLiteral("data"), QString::fromLatin1(part.toBase64())}, {QStringLiteral("size"), image.size()}});
        }
        return std::nullopt;
    }
};
