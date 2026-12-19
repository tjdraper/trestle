#include "LoopbackRunner.h"
#include "Protocol/RunnerConnection.h"

#include <QCoro/QCoroTask>
#include <QTcpServer>
#include <QtTest>

namespace {

const ClientHello hello{.name = QStringLiteral("Trestle"), .version = QStringLiteral("0.1.0"), .platform = QStringLiteral("Linux")};

PairingCode codeFor(const LoopbackRunner& runner) {
    return {.name = QStringLiteral("Ivy"),
            .addresses = {runner.address()},
            .pin = runner.pin(),
            .token = QStringLiteral("good"),
            .expiresAt = QDateTime::currentDateTimeUtc().addSecs(60)};
}

Failure::Kind failureDialing(const QStringList& addresses, const QByteArray& pin) {
    const NetworkTransport::Connected connected = QCoro::waitFor(NetworkTransport::network(addresses, pin));
    return connected.succeeded() ? Failure::Kind::Refused : connected.failure().kind;
}

} // namespace

// Every refusal here is over real TLS on loopback (the security rules in AGENTS.md).
class PinnedKeyTests : public QObject {
    Q_OBJECT

private slots:
    void aRunnerWithAnotherKeyIsRefusedBeforeAnythingIsSent() {
        // Arrange
        LoopbackRunner runner;
        QByteArray otherPin = runner.pin();
        otherPin[0] = otherPin.at(0) == 'a' ? 'b' : 'a';

        // Act
        const Failure::Kind failure = failureDialing({runner.address()}, otherPin);
        QTest::qWait(50);

        // Assert
        QCOMPARE(failure, Failure::Kind::WrongKey);
        QCOMPARE(runner.bytesReceived, 0);
    }

    void aRunnerWithoutTLS13IsRefused() {
        // Arrange
        LoopbackRunner runner(QSsl::TlsV1_2);

        // Act
        const Failure::Kind failure = failureDialing({runner.address()}, runner.pin());

        // Assert
        QCOMPARE(failure, Failure::Kind::Unreachable);
        QCOMPARE(runner.bytesReceived, 0);
    }

    void noAnsweringAddressIsUnreachable() {
        // Arrange: a port nothing listens on, since the server that had it has stopped.
        QTcpServer server;
        QVERIFY(server.listen(QHostAddress::LocalHost));
        const QString address = QStringLiteral("127.0.0.1:%1").arg(server.serverPort());
        server.close();

        // Act, Assert
        QCOMPARE(failureDialing({address}, QByteArray(32, '\0')), Failure::Kind::Unreachable);
        QCOMPARE(failureDialing({QStringLiteral("nonsense")}, QByteArray(32, '\0')), Failure::Kind::Unreachable);
    }

    void anAddressWithTheKeyWinsOverOneWithout() {
        // Arrange
        LoopbackRunner other;
        LoopbackRunner runner;

        // Act
        const NetworkTransport::Connected connected =
            QCoro::waitFor(NetworkTransport::network({other.address(), runner.address()}, runner.pin()));

        // Assert
        QVERIFY(connected.succeeded());
        QCOMPARE(other.bytesReceived, 0);
    }

    void pairingRegistersThisDeviceAndSignsItIn() {
        // Arrange
        LoopbackRunner runner;
        const std::optional<DeviceKey> key = DeviceKey::generate();
        QVERIFY(key.has_value());

        // Act
        const Outcome<RunnerConnection::Pairing> pairing =
            QCoro::waitFor(RunnerConnection::pair(codeFor(runner), QStringLiteral("clu"), *key, *key, hello));

        // Assert
        QVERIFY(pairing.succeeded());
        QVERIFY(pairing.value().connection->isSignedIn());
        QCOMPARE(pairing.value().runner.name, QStringLiteral("Ivy"));
        QCOMPARE(pairing.value().runner.pin, runner.pin());
        QCOMPARE(runner.deviceKeys.value(pairing.value().runner.deviceId), key->publicKey());
        QCOMPARE(runner.pairedDevice, (QJsonObject{{QStringLiteral("name"), QStringLiteral("clu")},
                                                   {QStringLiteral("kind"), QStringLiteral("app")},
                                                   {QStringLiteral("platform"), QStringLiteral("Linux")}}));

        // Act: connecting again later signs in with the same key.
        const Outcome<RunnerConnection::Ptr> again = QCoro::waitFor(RunnerConnection::connectTo(pairing.value().runner, *key, hello));

        // Assert
        QVERIFY(again.succeeded());
        QCOMPARE(again.value()->runnerVersion(), QStringLiteral("1.0"));
    }

    void aUsedCodeAndAnotherDevicesKeyAreRefused() {
        // Arrange
        LoopbackRunner runner;
        const std::optional<DeviceKey> key = DeviceKey::generate();
        const std::optional<DeviceKey> stranger = DeviceKey::generate();
        QVERIFY(key && stranger);
        PairingCode used = codeFor(runner);
        used.token = QStringLiteral("used");

        // Act
        const auto refused = QCoro::waitFor(RunnerConnection::pair(used, QStringLiteral("clu"), *key, *key, hello));
        const auto pairing = QCoro::waitFor(RunnerConnection::pair(codeFor(runner), QStringLiteral("clu"), *key, *key, hello));
        QVERIFY(pairing.succeeded());
        const auto impostor = QCoro::waitFor(RunnerConnection::connectTo(pairing.value().runner, *stranger, hello));

        // Assert
        QVERIFY(!refused.succeeded() && refused.failure().isRefusal(1005));
        QVERIFY(!impostor.succeeded() && impostor.failure().isRefusal(ErrorCode::signInFailed));
    }
};

QTEST_GUILESS_MAIN(PinnedKeyTests)
#include "PinnedKeyTests.moc"
