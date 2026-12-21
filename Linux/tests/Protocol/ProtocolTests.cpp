#include "Fixture.h"
#include "Protocol/AddressRace.h"
#include "Protocol/DeviceKey.h"
#include "Protocol/DeviceNotifications.h"
#include "Protocol/Frame.h"
#include "Protocol/PairingCode.h"
#include "Protocol/RunnerConnection.h"
#include "Protocol/SessionLink.h"
#include "Signatures.h"

#include <QCoro/QCoroTask>
#include <QJsonArray>
#include <QJsonDocument>
#include <QtTest>

namespace {

const ClientHello hello{.name = QStringLiteral("Trestle"), .version = QStringLiteral("0.1.0"), .platform = QStringLiteral("Linux")};

// A connection that has said hello over a fixture.
struct Played {
    std::shared_ptr<FixtureTransport> transport;
    Outcome<RunnerConnection::Ptr> opened;
};

Played play(const QString& fixture, const QString& connection) {
    auto transport = std::make_shared<FixtureTransport>(Fixture::load(fixture), connection);
    return {.transport = transport, .opened = QCoro::waitFor(RunnerConnection::open(transport, hello))};
}

RunnerConnection::Answer ask(const RunnerConnection::Ptr& connection, const QString& method, const QJsonObject& params = {}) {
    QFuture<RunnerConnection::Answer> answer = connection->call(method, params);
    if (!QTest::qWaitFor([&answer] { return answer.isFinished(); })) {
        return Failure{.kind = Failure::Kind::Closed, .message = QStringLiteral("no answer"), .data = {}};
    }
    return answer.result();
}

QString codeHolding(const QJsonObject& body) {
    return QStringLiteral("trestle-pair-1.") +
           QString::fromLatin1(
               QJsonDocument(body).toJson(QJsonDocument::Compact).toBase64(QByteArray::Base64UrlEncoding | QByteArray::OmitTrailingEquals));
}

QList<RunnerAddress> addresses(const QStringList& texts) {
    QList<RunnerAddress> read;
    for (const QString& text : texts) {
        read.append(RunnerAddress::read(text).value_or(RunnerAddress()));
    }
    return read;
}

const QString lan = QStringLiteral("10.0.0.9:4485");
const QString tailscale = QStringLiteral("100.115.153.27:4485");

} // namespace

class ProtocolTests : public QObject {
    Q_OBJECT

private slots:
    void messagesSplitAcrossReadsComeOutWhole() {
        // Arrange
        const QByteArray first = *Frame::encode(R"({"a":1})");
        const QByteArray stream = first + *Frame::encode(R"({"bb":22})");
        Frame::Reader reader;

        // Act
        const auto fromHead = reader.append(stream.first(3));
        const auto fromMiddle = reader.append(stream.sliced(3, first.size()));
        const auto fromTail = reader.append(stream.sliced(3 + first.size()));

        // Assert
        QVERIFY(fromHead && fromHead->isEmpty());
        QVERIFY(fromMiddle && fromTail);
        QCOMPARE(*fromMiddle, QList<QByteArray>{R"({"a":1})"});
        QCOMPARE(*fromTail, QList<QByteArray>{R"({"bb":22})"});
    }

    void aMessageOverTheLimitIsRefusedFromItsLengthAlone() {
        QVERIFY(!Frame::Reader().append(QByteArray::fromHex("01000001")));
        QVERIFY(Frame::Reader().append(QByteArray::fromHex("01000000")));
        QVERIFY(!Frame::Reader().append(QByteArray::fromHex("00000000")));
        QVERIFY(!Frame::encode({}));
        QVERIFY(!Frame::encode(QByteArray(Frame::maxMessageSize + 1, ' ')));
    }

    void aPairingCodeReadsAsTheRunnerWritesItAndAsATerminalWrapsIt() {
        // Arrange
        const QByteArray pin(32, '\x09');
        QString text = codeHolding({{QStringLiteral("name"), QStringLiteral("Clu")},
                                    {QStringLiteral("addresses"), QJsonArray{QStringLiteral("[fd7a::2]:4485"), tailscale}},
                                    {QStringLiteral("keyHash"), QString::fromLatin1(pin.toBase64())},
                                    {QStringLiteral("token"), QStringLiteral("tok")},
                                    {QStringLiteral("expiresAt"), QStringLiteral("2026-12-14T16:05:00.123Z")}});
        text.insert(40, QStringLiteral("\n"));

        // Act
        const std::optional<PairingCode> code = PairingCode::read(QStringLiteral("  ") + text + QStringLiteral("\n"));

        // Assert
        QVERIFY(code.has_value());
        QCOMPARE(code->name, QStringLiteral("Clu"));
        QCOMPARE(code->pin, pin);
        QCOMPARE(code->addresses.size(), 2);
        QCOMPARE(code->expiresAt.toUTC().time().hour(), 16);
    }

    void aPairingCodeWithoutAKeyToPinIsRefused() {
        // Arrange: the fixture's code carries "example" where the key hash goes.
        const Fixture fixture = Fixture::load(QStringLiteral("09-pairing.json"));
        QString code;
        for (const Fixture::Step& step : fixture.exchange) {
            if (code.isEmpty()) {
                code = step.message.value(u"result").toObject().value(u"code").toString();
            }
        }

        // Act, Assert
        QVERIFY(code.startsWith(u"trestle-pair-1."));
        QVERIFY(!PairingCode::read(code));
        QVERIFY(!PairingCode::read(QStringLiteral("not a code")));
        QVERIFY(!PairingCode::read(QStringLiteral("trestle-pair-1.%%%")));
    }

    void addressesNeedAHostAndAPort() {
        QVERIFY(RunnerAddress::read(QStringLiteral("100.64.0.2:4485")));
        QCOMPARE(RunnerAddress::read(QStringLiteral("[::1]:4485"))->host, QStringLiteral("::1"));
        for (const char* text : {"100.64.0.2", "[::1]4485", ":4485", "host:99999", "host:0", "[::1", "[]:1", ""}) {
            QVERIFY2(!RunnerAddress::read(QString::fromLatin1(text)), text);
        }
    }

    void tailscaleAddressesAreToldFromOthers() {
        for (const char* text : {"100.64.0.1:1", "100.127.255.254:1", "[fd7a:115c:a1e0::1]:1"}) {
            QVERIFY2(RunnerAddress::read(QString::fromLatin1(text))->isTailscale(), text);
        }
        for (const char* text : {"100.63.0.1:1", "100.128.0.1:1", "10.0.0.9:1", "192.168.1.2:1", "[fd00::1]:1", "studio.local:1"}) {
            QVERIFY2(!RunnerAddress::read(QString::fromLatin1(text))->isTailscale(), text);
        }
    }

    void theLocalNetworkWinsWhenItAnswersWhileTailscaleWaits() {
        // Arrange
        AddressRace race(addresses({tailscale, lan}));

        // Act
        race.connected(0);
        const bool waited = race.isHolding() && !race.isOver();
        race.connected(1);

        // Assert
        QVERIFY(waited);
        QCOMPARE(race.winner(), std::optional<qsizetype>(1));
    }

    void tailscaleWinsOnceTheOthersHadTheirWaitOrFailed() {
        // Arrange
        AddressRace waited(addresses({tailscale, lan}));
        AddressRace failedAfter(addresses({tailscale, lan}));
        AddressRace failedBefore(addresses({tailscale, lan}));

        // Act
        waited.connected(0);
        waited.waitOver();
        failedAfter.connected(0);
        failedAfter.failed(1);
        failedBefore.failed(1);
        failedBefore.connected(0);

        // Assert
        for (const AddressRace& race : {waited, failedAfter, failedBefore}) {
            QVERIFY(race.isOver());
            QCOMPARE(race.winner(), std::optional<qsizetype>(0));
        }
    }

    void aRaceNobodyWinsEndsWithoutAWinner() {
        // Arrange
        AddressRace failed(addresses({tailscale, lan}));
        AddressRace timedOut(addresses({lan}));

        // Act
        failed.failed(0);
        const bool waited = !failed.isOver();
        failed.failed(1);
        timedOut.waitOver();

        // Assert
        QVERIFY(waited);
        QVERIFY(failed.isOver() && !failed.winner());
        QVERIFY(timedOut.isOver() && !timedOut.winner());
        QVERIFY(AddressRace({}).isOver());
    }

    void aDeviceKeySignsAsTheRunnerChecksAndSurvivesBeingKept() {
        // Arrange
        const std::optional<DeviceKey> key = DeviceKey::generate();
        QVERIFY(key.has_value());

        // Act
        const std::optional<DeviceKey> kept = DeviceKey::read(key->privateForm());

        // Assert
        QVERIFY(kept.has_value());
        QCOMPARE(key->publicKey().size(), 65);
        QCOMPARE(key->publicKey().at(0), '\x04');
        QCOMPARE(kept->publicKey(), key->publicKey());
        QVERIFY(isSignedBy(key->publicKey(), "statement", kept->sign("statement")));
        QVERIFY(!isSignedBy(key->publicKey(), "another", kept->sign("statement")));
        QVERIFY(!DeviceKey::read("not a key"));
    }

    void everyRunnerMessageInEveryFixtureDecodes() {
        // Arrange
        const QStringList decoded{
            QStringLiteral("connection/closing"),   QStringLiteral("line/changed"),        QStringLiteral("settings/changed"),
            QStringLiteral("runner/changed"),
            QStringLiteral("line/login/prompt"),    QStringLiteral("line/login/finished"), QStringLiteral("pairing/completed"),
            QStringLiteral("projects/changed"),     QStringLiteral("sessions/changed"),    QStringLiteral("session/event"),
            QStringLiteral("session/caughtUp"),     QStringLiteral("session/reset"),       QStringLiteral("session/state"),
            QStringLiteral("permission/requested"), QStringLiteral("permission/resolved"), QStringLiteral("form/requested"),
            QStringLiteral("form/resolved")};
        QSet<QString> seen;

        for (const QString& name : Fixture::names()) {
            for (const Fixture::Step& step : Fixture::load(name).exchange) {
                const QString method = step.message.value(u"method").toString();
                if (!step.isFromRunner || !decoded.contains(method)) {
                    continue;
                }
                // Act
                const RunnerNotification::Any read = RunnerNotification::read(method, step.message.value(u"params").toObject());

                // Assert
                QVERIFY2(!std::holds_alternative<RunnerNotification::Other>(read), qPrintable(name + u' ' + method));
                seen.insert(method);
            }
        }
        QCOMPARE(seen.size(), decoded.size());
    }

    void everyLineDeviceAndSettingInAnAnswerDecodes() {
        // Arrange
        int checked = 0;

        for (const QString& name : Fixture::names()) {
            for (const Fixture::Step& step : Fixture::load(name).exchange) {
                // Act, Assert
                const QJsonObject result = step.message.value(u"result").toObject();
                for (const auto& line : result.value(u"lines").toArray()) {
                    const std::optional<Line> read = Line::read(line.toObject());
                    QVERIFY2(read && read->state != Line::State::Unknown, qPrintable(name));
                    ++checked;
                }
                for (const auto& device : result.value(u"devices").toArray()) {
                    QVERIFY2(Device::read(device.toObject()), qPrintable(name));
                    ++checked;
                }
                if (result.contains(u"settings")) {
                    QVERIFY2(RunnerSettings::read(result.value(u"settings").toObject()), qPrintable(name));
                    ++checked;
                }
                if (result.contains(u"notifications")) {
                    QVERIFY2(DeviceNotifications::read(result), qPrintable(name));
                    ++checked;
                }
            }
        }
        QVERIFY(checked > 4);
    }

    void everySessionProjectAndHitInAnAnswerDecodes() {
        // Arrange
        int sessions = 0;
        int projects = 0;
        int hits = 0;

        for (const QString& name : Fixture::names()) {
            for (const Fixture::Step& step : Fixture::load(name).exchange) {
                // Act, Assert
                const QJsonObject result = step.message.value(u"result").toObject();
                for (const auto& session : result.value(u"sessions").toArray()) {
                    const std::optional<SessionSummary> read = SessionSummary::read(session.toObject());
                    QVERIFY2(read && read->state != SessionState::Unknown && read->updatedAt.isValid(), qPrintable(name));
                    ++sessions;
                }
                const QList<Project> listed = Project::readList(result);
                QCOMPARE(listed.size(), result.value(u"projects").toArray().size());
                projects += static_cast<int>(listed.size());
                const SearchPage page = SearchPage::read(result);
                QCOMPARE(page.hits.size(), result.value(u"hits").toArray().size());
                hits += static_cast<int>(page.hits.size());
            }
        }
        QVERIFY(sessions > 0 && projects > 0 && hits > 0);
    }

    void aFormOutsideAnySessionIsTheLines() {
        // Arrange
        QList<RunnerNotification::Any> read;
        for (const Fixture::Step& step : Fixture::load(QStringLiteral("13-subagents-errors-and-rewrites.json")).exchange) {
            const QJsonObject params = step.message.value(u"params").toObject();
            if (step.isFromRunner && params.contains(u"lineId")) {
                // Act
                read.append(RunnerNotification::read(step.message.value(u"method").toString(), params));
            }
        }

        // Assert
        QVERIFY(read.size() >= 2);
        const auto* asked = std::get_if<RunnerNotification::LineFormAsked>(&read.constFirst());
        QVERIFY(asked != nullptr);
        QCOMPARE(asked->lineId, QStringLiteral("claude"));
        QCOMPARE(asked->request.kind, PersonRequest::Kind::Form);
        QCOMPARE(asked->request.request.value(u"mode").toString(), QStringLiteral("url"));
        for (qsizetype index = 1; index < read.size(); ++index) {
            const auto* resolved = std::get_if<RunnerNotification::LineFormResolved>(&read.at(index));
            QVERIFY(resolved != nullptr);
            QCOMPARE(resolved->formId, asked->request.requestId);
        }
    }

    void aUsageLimitFailedPairingsAndFoldersTheRunnerCantOpenAreRead() {
        // Arrange
        const Played played = play(QStringLiteral("21-notices.json"), QStringLiteral("mac"));
        QVERIFY(played.opened.succeeded());
        const RunnerConnection::Ptr connection = played.opened.value();
        QList<RunnerNotification::Any> notified;
        connect(connection.get(), &RunnerConnection::notified, this,
                [&notified](const RunnerNotification::Any& notification) { notified.append(notification); });

        // Act
        const RunnerConnection::Answer listed = ask(connection, QStringLiteral("lines/list"));
        const RunnerConnection::Answer status = ask(connection, QStringLiteral("runner/status"));
        QTRY_COMPARE(notified.size(), 2);

        // Assert
        QCOMPARE(played.transport->mismatch, QString());
        const std::optional<Line> line = Line::read(listed.value().value(u"lines").toArray().first().toObject());
        QVERIFY(line && line->quota.pools.size() == 1);
        const Line::Quota::Pool& pool = line->quota.pools.constFirst();
        QVERIFY(pool.isExhausted());
        QVERIFY(pool.meters.constFirst().isExceeded());
        QCOMPARE(pool.meters.constFirst().resetsAt, QDateTime::fromString(QStringLiteral("2026-12-16T15:00:00Z"), Qt::ISODate));
        const std::optional<RunnerStatus> runner = RunnerStatus::read(status.value().value(u"runner").toObject());
        QVERIFY(runner && runner->isMac());
        QCOMPARE(runner->pairingFailures->count, 3);
        const auto* changed = std::get_if<RunnerNotification::RunnerChanged>(&notified.constFirst());
        QVERIFY(changed != nullptr);
        QCOMPARE(changed->runner.pairingFailures->count, 4);
        const auto* projects = std::get_if<RunnerNotification::ProjectsChanged>(&notified.constLast());
        QVERIFY(projects != nullptr);
        QList<Project::Access> access;
        for (const Project& project : projects->projects) {
            access.append(project.access);
        }
        QCOMPARE(access, (QList{Project::Access::Denied, Project::Access::Waiting, Project::Access::Readable}));
    }

    void notificationChoicesSendOnlyWhatChanged() {
        // Arrange
        const NotificationChoices current;
        const NotificationChoices chosen{.needsYou = true, .finished = false, .buildExpiry = true};

        // Act, Assert
        QCOMPARE(chosen.updateFrom(current), (QJsonObject{{QStringLiteral("finished"), false}}));
        QVERIFY(current.updateFrom(current).isEmpty());
    }

    void aBuildExpirySettingIsSentOnlyWhenTheRunnerHasOne() {
        // Arrange
        RunnerSettings older;
        RunnerSettings newer;
        newer.buildExpiryWarnings = true;
        RunnerSettings changed = newer;
        changed.buildExpiryWarnings = false;

        // Act, Assert
        QVERIFY(older.updateFrom(older).isEmpty());
        QCOMPARE(changed.updateFrom(newer).value(u"settings").toObject(), (QJsonObject{{QStringLiteral("buildExpiryWarnings"), false}}));
    }

    void aSessionLinkIsTheOneTheSpecSays() {
        // Arrange
        QFile file(QStringLiteral(FIXTURES "/../session-links.json"));
        QVERIFY(file.open(QIODevice::ReadOnly));
        const QJsonObject shared = QJsonDocument::fromJson(file.readAll()).object();
        const QJsonArray links = shared.value(u"valid").toArray();
        QVERIFY(!links.isEmpty());

        for (const auto& value : links) {
            const QJsonObject link = value.toObject();

            // Act
            const QByteArray pin = QByteArray::fromBase64(link.value(u"keyHash").toString().toLatin1());
            const QString text = SessionLink::text(pin, link.value(u"sessionId").toString());

            // Assert
            QCOMPARE(text, link.value(u"link").toString());
            QCOMPARE(SessionLink::read(text), std::optional(SessionLink{.pin = pin, .sessionId = link.value(u"sessionId").toString()}));
        }
        for (const auto& value : shared.value(u"validWithExtras").toArray()) {
            const std::optional<SessionLink> read = SessionLink::read(value.toObject().value(u"link").toString());
            QVERIFY(read.has_value());
            QCOMPARE(read->sessionId, value.toObject().value(u"sessionId").toString());
        }
        const QJsonArray invalid = shared.value(u"invalid").toArray();
        QVERIFY(!invalid.isEmpty());
        for (const auto& value : invalid) {
            QVERIFY2(!SessionLink::read(value.toString()), qPrintable(value.toString()));
        }
        QVERIFY(SessionLink::text({}, QStringLiteral("claude:1")).isEmpty());
    }

    void aPieceSaysWhereItStartsAndWhatsMissing() {
        // Arrange
        QList<SessionPiece> pieces;
        std::optional<OpenedSession> opened;
        for (const Fixture::Step& step : Fixture::load(QStringLiteral("23-opening-in-pieces.json")).exchange) {
            const QJsonObject result = step.message.value(u"result").toObject();
            if (const auto piece = SessionPiece::read(result)) {
                pieces.append(*piece);
            } else if (result.contains(u"replay")) {
                opened = OpenedSession::read(result);
            }
        }

        // Assert
        QVERIFY(opened && opened->isFull && opened->session);
        QCOMPARE(opened->earlier, QStringLiteral("s7:8"));
        QVERIFY(!opened->standing.isEmpty());
        QCOMPARE(pieces.size(), 2);
        QVERIFY(!pieces.constFirst().reachesBefore);
        QVERIFY(pieces.constFirst().earlier.isEmpty());
        QVERIFY(!pieces.constLast().events.isEmpty());
    }

    void loweringOversightFollowsTheManifestsOrder() {
        // Arrange
        const Oversight oversight{.modes = {QStringLiteral("plan"), QStringLiteral("default"), QStringLiteral("bypass")},
                                  .configOptions = {{QStringLiteral("mode"), {QStringLiteral("plan"), QStringLiteral("default")}}}};
        const auto lowers = [&oversight](const QString& option, const QString& from, const QString& next) {
            return oversight.isLoweredBy({.configId = option, .value = next}, from);
        };

        // Assert
        QVERIFY(lowers({}, QStringLiteral("plan"), QStringLiteral("default")));
        QVERIFY(!lowers({}, QStringLiteral("bypass"), QStringLiteral("plan")));
        QVERIFY(lowers(QStringLiteral("mode"), QStringLiteral("default"), QStringLiteral("brandNew")));
        QVERIFY(lowers(QStringLiteral("mode"), QStringLiteral("unknown"), QStringLiteral("default")));
        QVERIFY(!lowers(QStringLiteral("model"), QStringLiteral("haiku"), QStringLiteral("opus")));
    }

    void aLocalConnectionIsSignedInFromHello() {
        // Act
        const Played played = play(QStringLiteral("01-session-listed-and-opened.json"), QStringLiteral("mac"));

        // Assert
        QVERIFY(played.opened.succeeded());
        QVERIFY(played.opened.value()->isSignedIn());
        QVERIFY(!played.opened.value()->runnerName().isEmpty());
        QCOMPARE(played.transport->sent.constFirst().value(u"params").toObject().value(u"interactive").toBool(), true);
    }

    void aRunnerThatSpeaksNoOlderVersionIsRefused() {
        // Act
        const Played played = play(QStringLiteral("12-versions-tokens-and-presence.json"), QStringLiteral("older"));

        // Assert
        QVERIFY(!played.opened.succeeded());
        QVERIFY(played.opened.failure().isRefusal(ErrorCode::unsupportedVersion));
    }

    void signingInSignsTheStatementForThisRunnerAndDevice() {
        // Arrange
        const Played played = play(QStringLiteral("12-versions-tokens-and-presence.json"), QStringLiteral("phone"));
        QVERIFY(played.opened.succeeded());
        const RunnerConnection::Ptr& connection = played.opened.value();
        const bool wasSignedIn = connection->isSignedIn();
        const std::optional<DeviceKey> key = DeviceKey::generate();
        QVERIFY(key.has_value());
        const QByteArray pin(32, '\x07');
        const PairedRunner runner{.name = QStringLiteral("Ivy"), .addresses = {}, .pin = pin, .deviceId = QStringLiteral("d_2kq7")};

        // Act
        const Outcome<bool> signedIn = QCoro::waitFor(connection->signIn(runner, *key));

        // Assert
        QVERIFY(!wasSignedIn);
        QVERIFY(signedIn.succeeded());
        QVERIFY(connection->isSignedIn());
        QCOMPARE(connection->runnerName(), QStringLiteral("Ivy"));
        QCOMPARE(played.transport->mismatch, QString());
        // The fixture's nonce for this challenge, signed over the lines spec §4 lists.
        const QByteArray statement = "trestle-sign-in-v1\n" + pin.toBase64() + "\nd_2kq7\nZmlyc3Qgbm9uY2UgZXhhbXBsZQ==";
        const QJsonObject proof = played.transport->sent.constLast().value(u"params").toObject();
        QVERIFY(isSignedBy(key->publicKey(), statement, QByteArray::fromBase64(proof.value(u"signature").toString().toLatin1())));
    }

    void connectionClosingCarriesItsReason() {
        // Arrange
        const Played played = play(QStringLiteral("12-versions-tokens-and-presence.json"), QStringLiteral("stale"));
        QVERIFY(played.opened.succeeded());

        // Act
        const QJsonObject token{{QStringLiteral("deviceId"), QStringLiteral("d_9pad")}, {QStringLiteral("token"), QStringLiteral("t")}};
        const RunnerConnection::Answer answer = ask(played.opened.value(), QStringLiteral("auth/token"), token);

        // Assert
        QVERIFY(answer.succeeded());
        QCOMPARE(played.opened.value()->closingReason(), QStringLiteral("tokenExpired"));
    }

    void onlyWhatChangedIsSentAndTurningRunnersOnSaysAPersonChoseIt() {
        // Arrange
        const RunnerSettings current;
        RunnerSettings longer = current;
        longer.closeIdleSessionsAfter = 1800;
        RunnerSettings allowing = current;
        allowing.allowRunners = true;

        // Act, Assert
        QVERIFY(current.updateFrom(current).isEmpty());
        QCOMPARE(longer.updateFrom(current),
                 (QJsonObject{{QStringLiteral("settings"), QJsonObject{{QStringLiteral("closeIdleSessionsAfter"), 1800}}}}));
        QCOMPARE(allowing.updateFrom(current),
                 (QJsonObject{{QStringLiteral("settings"), QJsonObject{{QStringLiteral("allowRunners"), true}}},
                              {QStringLiteral("byPerson"), true}}));
        QVERIFY(!current.updateFrom(allowing).contains(u"byPerson"));
    }

    void aClosedConnectionAnswersWhatWasAskedAndWhatIsAsked() {
        // Arrange
        const Played played = play(QStringLiteral("01-session-listed-and-opened.json"), QStringLiteral("mac"));
        QVERIFY(played.opened.succeeded());
        const RunnerConnection::Ptr& connection = played.opened.value();

        // Act: the fixture's next request is another, so its transport closes.
        const RunnerConnection::Answer waiting = ask(connection, QStringLiteral("ping"));
        const RunnerConnection::Answer after = ask(connection, QStringLiteral("ping"));

        // Assert
        QVERIFY(connection->isClosed());
        for (const RunnerConnection::Answer& answer : {waiting, after}) {
            QVERIFY(!answer.succeeded());
            QCOMPARE(answer.failure().kind, Failure::Kind::Closed);
        }
    }
};

QTEST_GUILESS_MAIN(ProtocolTests)
#include "ProtocolTests.moc"
