#include "../Protocol/LoopbackRunner.h"
#include "../Runners/FakeRunner.h"
#include "Pairing/AddRunnerForm.h"
#include "Pairing/DeviceKeyring.h"
#include "Pairing/DeviceRow.h"
#include "Pairing/PairDeviceForm.h"
#include "Pairing/PresenceKey.h"
#include "Pairing/QRCode.h"
#include "Runners/RunnersStore.h"

#include <QFile>
#include <QPainter>
#include <QTemporaryDir>
#include <QtTest>

namespace {

// A keyring in memory, so no test touches the user's own.
class FakeKeyring : public DeviceKeyring {
public:
    Status readStatus = Status::Done;
    Status writeStatus = Status::Done;
    QByteArray kept = "[]";
    int writes = 0;

    QCoro::Task<Reading> read() override {
        co_return Reading{.status = readStatus, .credentials = decodeCredentials(kept).value_or(QList<DeviceCredential>())};
    }
    QCoro::Task<Status> write(QList<DeviceCredential> credentials) override {
        ++writes;
        if (writeStatus == Status::Done) {
            kept = encodeCredentials(credentials);
        }
        co_return writeStatus;
    }
};

const QString password = QStringLiteral("the account’s password");

QCoro::Task<AccountPassword::Check> checkPassword(QString given) {
    co_return given == password ? AccountPassword::Check::Right : AccountPassword::Check::Wrong;
}

QString codeText(const LoopbackRunner& runner, int secondsLeft = 60) {
    const QJsonObject body{
        {QStringLiteral("name"), QStringLiteral("Ivy")},
        {QStringLiteral("addresses"), QJsonArray{runner.address()}},
        {QStringLiteral("keyHash"), QString::fromLatin1(runner.pin().toBase64())},
        {QStringLiteral("token"), QStringLiteral("good")},
        {QStringLiteral("expiresAt"), QDateTime::currentDateTimeUtc().addSecs(secondsLeft).toString(Qt::ISODate)},
    };
    return QStringLiteral("trestle-pair-1.") +
           QString::fromLatin1(
               QJsonDocument(body).toJson(QJsonDocument::Compact).toBase64(QByteArray::Base64UrlEncoding | QByteArray::OmitTrailingEquals));
}

QJsonObject pairingWindow(const QString& pairingId) {
    return FakeRunner::result({{QStringLiteral("pairingId"), pairingId},
                               {QStringLiteral("code"), QStringLiteral("trestle-pair-1.abc")},
                               {QStringLiteral("expiresAt"), QDateTime::currentDateTimeUtc().addSecs(300).toString(Qt::ISODate)}});
}

} // namespace

class PairingTests : public QObject {
    Q_OBJECT

private slots:
    void aCodeDrawnAsAQRCodeReadsBackFromAPictureOfIt() {
        // Arrange
        const LoopbackRunner runner;
        const QString code = codeText(runner);
        const QImage drawn = QRCode::image(code);
        QImage screenshot(900, 700, QImage::Format_RGB32);
        screenshot.fill(QColor(0x1a, 0x1b, 0x26));
        QPainter painter(&screenshot);
        painter.fillRect(200, 100, 500, 500, Qt::white);
        painter.drawImage(QRect(240, 140, 420, 420), drawn);
        painter.end();

        // Act, Assert
        QVERIFY(!drawn.isNull());
        QCOMPARE(QRCode::read(screenshot), std::optional(code));
        QVERIFY(!QRCode::read(QImage()));
        QImage blank(100, 100, QImage::Format_RGB32);
        blank.fill(Qt::white);
        QVERIFY(!QRCode::read(blank));
    }

    void pairingKeepsTheCredentialAndConnectsWithItNextTime() {
        // Arrange
        LoopbackRunner runner;
        FakeKeyring keyring;
        FakeRunner local;
        RunnersStore store(keyring, local.link(true), &checkPassword);
        QCoro::waitFor(store.start());
        AddRunnerForm form;
        form.setProperty("runners", QVariant::fromValue(&store));
        const QSignalSpy paired(&form, &AddRunnerForm::paired);

        // Act
        form.setCode(codeText(runner));
        form.pair(password);
        QTRY_COMPARE(paired.count(), 1);
        RunnersStore next(keyring, local.link(true), &checkPassword);
        QCoro::waitFor(next.start());

        // Assert
        QTRY_VERIFY(store.links().at(1)->isConnected());
        QCOMPARE(next.links().size(), 2);
        QTRY_VERIFY(next.links().at(1)->isConnected());
        QCOMPARE(next.pairedNames(), QStringLiteral("Ivy"));
        QCOMPARE(runner.deviceKeys.size(), 1);
    }

    void pairingAgainReplacesTheRunner() {
        // Arrange
        LoopbackRunner runner;
        FakeKeyring keyring;
        FakeRunner local;
        RunnersStore store(keyring, local.link(true), &checkPassword);
        QCoro::waitFor(store.start());
        const std::optional<PairingCode> code = PairingCode::read(codeText(runner));
        QVERIFY(code.has_value());

        // Act
        const Outcome<RunnerLink*> first = QCoro::waitFor(store.pair(*code, password));
        const Outcome<RunnerLink*> second = QCoro::waitFor(store.pair(*code, password));

        // Assert
        QVERIFY(first.succeeded() && second.succeeded());
        QCOMPARE(store.links().size(), 2);
        QCOMPARE(decodeCredentials(keyring.kept)->size(), 1);
        // The device this one was is revoked there.
        QTRY_VERIFY(runner.asked.contains(QStringLiteral("devices/revoke")));
    }

    void aKeyringThatCantBeReadIsNeverWrittenOver() {
        // Arrange
        LoopbackRunner runner;
        FakeKeyring keyring;
        keyring.readStatus = DeviceKeyring::Status::Locked;
        FakeRunner local;
        RunnersStore store(keyring, local.link(true), &checkPassword);
        QCoro::waitFor(store.start());
        const std::optional<PairingCode> code = PairingCode::read(codeText(runner));
        QVERIFY(code.has_value());

        // Act
        const Outcome<RunnerLink*> refused = QCoro::waitFor(store.pair(*code, password));

        // Assert
        QVERIFY(!refused.succeeded());
        QCOMPARE(refused.failure().kind, Failure::Kind::Keyring);
        QCOMPARE(keyring.writes, 0);
        // Nor is the code used up.
        QVERIFY(runner.asked.isEmpty());
        QVERIFY(!store.loadFailure().isEmpty());
    }

    void aPairingThatCantBeKeptIsRevoked() {
        // Arrange
        LoopbackRunner runner;
        FakeKeyring keyring;
        keyring.writeStatus = DeviceKeyring::Status::Failed;
        FakeRunner local;
        RunnersStore store(keyring, local.link(true), &checkPassword);
        QCoro::waitFor(store.start());
        const std::optional<PairingCode> code = PairingCode::read(codeText(runner));
        QVERIFY(code.has_value());

        // Act
        const Outcome<RunnerLink*> refused = QCoro::waitFor(store.pair(*code, password));

        // Assert
        QVERIFY(!refused.succeeded());
        QCOMPARE(runner.asked.constLast(), QStringLiteral("devices/revoke"));
        QCOMPARE(store.links().size(), 1);
    }

    void forgettingARunnerRevokesThisDeviceAndRemovesItsKey() {
        // Arrange
        LoopbackRunner runner;
        FakeKeyring keyring;
        FakeRunner local;
        RunnersStore store(keyring, local.link(true), &checkPassword);
        QCoro::waitFor(store.start());
        const std::optional<PairingCode> code = PairingCode::read(codeText(runner));
        QVERIFY(code.has_value());
        const Outcome<RunnerLink*> paired = QCoro::waitFor(store.pair(*code, password));
        QVERIFY(paired.succeeded());
        QTRY_VERIFY(paired.value()->isConnected());
        store.choose(paired.value()->linkId());

        // Act
        store.forget(paired.value()->linkId());

        // Assert
        QTRY_COMPARE(keyring.kept, QByteArray("[]"));
        QVERIFY(runner.asked.contains(QStringLiteral("devices/revoke")));
        QCOMPARE(store.links().size(), 1);
        QCOMPARE(store.chosen(), store.local());
    }

    void textThatIsntACodeAndAnExpiredOneConnectNowhere() {
        // Arrange
        const LoopbackRunner runner;
        FakeKeyring keyring;
        FakeRunner local;
        RunnersStore store(keyring, local.link(true), &checkPassword);
        AddRunnerForm form;
        form.setProperty("runners", QVariant::fromValue(&store));

        // Act
        form.setCode(QStringLiteral("hello"));
        form.pair(password);
        const QString notACode = form.failure();
        form.setCode(codeText(runner, -5));
        form.pair(password);

        // Assert
        QVERIFY(notACode.contains(QStringLiteral("isn’t a Trestle pairing code")));
        QVERIFY(form.failure().contains(QStringLiteral("expired")));
        QVERIFY(!form.isPairing());
        QVERIFY(runner.asked.isEmpty());
    }

    void aPairingWindowNeedsTheAccountPassword() {
        // Arrange
        FakeRunner runner;
        runner.answers.insert(QStringLiteral("pairing/open"), pairingWindow(QStringLiteral("pw_1")));
        const RunnerLink::Ptr link = runner.link(true);
        link->start();
        QTRY_VERIFY(link->isConnected());
        PairDeviceForm form;
        form.setLink(link.get());

        // Act
        form.open(QString(), false);
        const bool askedWithout = !runner.paramsOf(QStringLiteral("pairing/open")).isEmpty();
        form.open(QStringLiteral("a password"), false);
        QTRY_VERIFY(form.isOpen());
        runner.notify(QStringLiteral("pairing/completed"),
                      {{QStringLiteral("pairingId"), QStringLiteral("pw_1")},
                       {QStringLiteral("device"), QJsonObject{{QStringLiteral("deviceId"), QStringLiteral("d_1")},
                                                              {QStringLiteral("name"), QStringLiteral("Phone")}}}});

        // Assert
        QTRY_COMPARE(form.pairedName(), QStringLiteral("Phone"));
        QVERIFY(!askedWithout);
        QVERIFY(form.secondsLeft() > 290);
        QCOMPARE(runner.paramsOf(QStringLiteral("pairing/open")).constFirst(),
                 (QJsonObject{{QStringLiteral("byPerson"), true},
                              {QStringLiteral("forRunner"), false},
                              {QStringLiteral("presence"), QJsonObject{{QStringLiteral("kind"), QStringLiteral("password")},
                                                                       {QStringLiteral("password"), QStringLiteral("a password")}}}}));
        link->stop();
    }

    void aWrongPasswordSaysSoAndOpensNothing() {
        // Arrange
        FakeRunner runner;
        runner.answers.insert(QStringLiteral("pairing/open"), FakeRunner::error(1002, QStringLiteral("That isn’t the password.")));
        const RunnerLink::Ptr link = runner.link(true);
        link->start();
        QTRY_VERIFY(link->isConnected());
        PairDeviceForm form;
        form.setLink(link.get());

        // Act
        form.open(QStringLiteral("wrong"), false);

        // Assert
        QTRY_COMPARE(form.failure(), QStringLiteral("That isn’t the password."));
        QVERIFY(!form.isOpen() && form.code().isEmpty());
        link->stop();
    }

    void aPresenceKeyOpensOnlyWithThePasswordItWasSealedWith() {
        // Arrange
        const std::optional<DeviceKey> key = DeviceKey::generate();
        QVERIFY(key.has_value());

        // Act
        const QByteArray sealed = PresenceKey::seal(*key, password);
        const std::optional<DeviceKey> opened = PresenceKey::unseal(sealed, password);
        QByteArray changed = sealed;
        changed.back() = changed.back() == 'a' ? 'b' : 'a';

        // Assert
        QVERIFY(opened.has_value());
        QCOMPARE(opened->publicKey(), key->publicKey());
        QVERIFY(!sealed.contains(key->privateForm().sliced(40, 16)));
        QVERIFY(!PresenceKey::unseal(sealed, QStringLiteral("another")));
        QVERIFY(!PresenceKey::unseal(changed, password));
        QVERIFY(!PresenceKey::unseal({}, password));
        QVERIFY(sealed != PresenceKey::seal(*key, password));
    }

    void anotherComputersRunnerOpensAWindowForTheRightPasswordAndNeverSeesIt() {
        // Arrange
        LoopbackRunner runner;
        FakeKeyring keyring;
        FakeRunner local;
        RunnersStore store(keyring, local.link(true), &checkPassword);
        QCoro::waitFor(store.start());
        const std::optional<PairingCode> code = PairingCode::read(codeText(runner));
        QVERIFY(code.has_value());
        const Outcome<RunnerLink*> paired = QCoro::waitFor(store.pair(*code, password));
        QVERIFY(paired.succeeded());
        QTRY_VERIFY(paired.value()->isConnected());
        PairDeviceForm form;
        form.setLink(paired.value());

        // Act
        form.open(QStringLiteral("another"), false);
        QTRY_VERIFY(!form.failure().isEmpty());
        const bool askedWithWrongPassword = runner.asked.contains(QStringLiteral("pairing/open"));
        form.open(password, false);

        // Assert
        QTRY_VERIFY(form.isOpen());
        QVERIFY(!askedWithWrongPassword);
        QVERIFY(form.failure().isEmpty());
        QVERIFY(!runner.received.contains(password.toUtf8()));
        QVERIFY(!runner.received.contains("another"));
        QVERIFY(runner.presenceKeys.value(QStringLiteral("d_1")) != runner.deviceKeys.value(QStringLiteral("d_1")));
    }

    void aRunnerPairedWithoutAPresenceKeyOpensNoWindow() {
        // Arrange
        FakeRunner runner;
        const RunnerLink::Ptr link = runner.link(false);
        link->start();
        QTRY_VERIFY(link->isConnected());
        PairDeviceForm form;
        form.setLink(link.get());

        // Act
        form.open(password, false);
        QTest::qWait(20);

        // Assert
        QVERIFY(!link->canOpenPairing());
        QVERIFY(runner.paramsOf(QStringLiteral("pairing/open")).isEmpty());
        link->stop();
    }

    void aWrongPasswordLeavesTheCodeUnused() {
        // Arrange
        LoopbackRunner runner;
        FakeKeyring keyring;
        FakeRunner local;
        RunnersStore store(keyring, local.link(true), &checkPassword);
        QCoro::waitFor(store.start());
        const std::optional<PairingCode> code = PairingCode::read(codeText(runner));
        QVERIFY(code.has_value());

        // Act
        const Outcome<RunnerLink*> refused = QCoro::waitFor(store.pair(*code, QStringLiteral("another")));

        // Assert
        QVERIFY(!refused.succeeded());
        QCOMPARE(refused.failure().kind, Failure::Kind::Password);
        QVERIFY(runner.asked.isEmpty());
        QCOMPARE(keyring.writes, 0);
    }

    void theHelpersAnswerSaysWhetherThePasswordIsRight() {
        // Arrange: a stand-in that takes one password, ending with the NUL pam_unix sends.
        const QTemporaryDir folder;
        const QString helper = folder.filePath(QStringLiteral("chkpwd"));
        QFile file(helper);
        QVERIFY(file.open(QIODevice::WriteOnly));
        file.write(
            "#!/bin/sh\n[ \"$2\" = nonull ] || exit 4\n[ \"$(/usr/bin/od -An -c | /usr/bin/tr -d ' \\n')\" = 'good\\0' ] || exit 7\n");
        file.close();
        QVERIFY(file.setPermissions(QFile::ReadOwner | QFile::WriteOwner | QFile::ExeOwner));
        const auto check = [](const QString& program, const QString& text) {
            return QCoro::waitFor(AccountPassword::checkWith(program, QStringLiteral("clu"), text));
        };

        // Act, Assert
        QCOMPARE(check(helper, QStringLiteral("good")), AccountPassword::Check::Right);
        QCOMPARE(check(helper, QStringLiteral("bad")), AccountPassword::Check::Wrong);
        QCOMPARE(check(helper, QString()), AccountPassword::Check::Wrong);
        QCOMPARE(check({}, QStringLiteral("good")), AccountPassword::Check::Unavailable);
        QCOMPARE(check(folder.filePath(QStringLiteral("missing")), QStringLiteral("good")), AccountPassword::Check::Unavailable);
    }

    void closingTheSheetClosesAnUnusedWindowEvenOneStillOpening() {
        // Arrange
        FakeRunner runner;
        runner.answers.insert(QStringLiteral("pairing/open"), pairingWindow(QStringLiteral("pw_1")));
        const RunnerLink::Ptr link = runner.link(true);
        link->start();
        QTRY_VERIFY(link->isConnected());
        auto open = std::make_unique<PairDeviceForm>();
        auto opening = std::make_unique<PairDeviceForm>();
        open->setLink(link.get());
        opening->setLink(link.get());
        open->open(QStringLiteral("a password"), false);
        QTRY_VERIFY(open->isOpen());

        // Act
        open.reset();
        const qsizetype closedWhenOpen = runner.paramsOf(QStringLiteral("pairing/close")).size();
        opening->open(QStringLiteral("a password"), false);
        opening.reset();

        // Assert
        QCOMPARE(closedWhenOpen, 1);
        QTRY_COMPARE(runner.paramsOf(QStringLiteral("pairing/close")).size(), 2);
        link->stop();
    }

    void credentialsThatArentWholeAreRefused() {
        QVERIFY(!decodeCredentials("not json"));
        QVERIFY(!decodeCredentials(R"([{"name": "Ivy", "addresses": ["10.0.0.9:1"], "pin": "AA==", "deviceId": "d", "key": ""}])"));
        QCOMPARE(decodeCredentials("[]")->size(), 0);
    }

    void aDeviceSaysWhenItsBuildStopsOpening() {
        // Arrange
        const QDateTime now = QDateTime::currentDateTimeUtc();
        Device device;
        device.deviceId = QStringLiteral("d_1");
        device.name = QStringLiteral("Phone");
        device.kind = QStringLiteral("app");
        device.platform = QStringLiteral("iOS");
        device.lastSeenAt = now.addSecs(-300);

        // Act
        const DeviceRow withoutExpiry(device, now);
        device.appExpiresAt = now.addDays(3);
        const DeviceRow soon(device, now);
        device.appExpiresAt = now.addDays(-1);
        const DeviceRow expired(device, now);

        // Assert
        QCOMPARE(withoutExpiry.summary(), QStringLiteral("App on iOS, last seen 5 minutes ago"));
        QVERIFY(withoutExpiry.expiryText().isEmpty());
        QVERIFY(soon.expiresSoon() && !soon.hasExpired());
        QVERIFY(expired.hasExpired() && !expired.expiresSoon());
    }
};

QTEST_MAIN(PairingTests)
#include "PairingTests.moc"
