#include "FakeRunner.h"
#include "Runners/Settings/RunnerSettingsForm.h"

#include <QtTest>

namespace {

const QString claude = QStringLiteral("claude");
const QString loginPrompt = QStringLiteral("line/login/prompt");

QJsonObject promptFor(const QString& loginId, const QString& url, bool expectsInput) {
    return {{QStringLiteral("loginId"), loginId},
            {QStringLiteral("text"), QStringLiteral("Open this link")},
            {QStringLiteral("url"), url},
            {QStringLiteral("expectsInput"), expectsInput}};
}

} // namespace

class RunnerLinkTests : public QObject {
    Q_OBJECT

private slots:
    void aConnectedRunnerShowsItsLinesLoginState() {
        // Arrange
        FakeRunner runner;
        const RunnerLink::Ptr link = runner.link(true);

        // Act
        link->start();
        QTRY_VERIFY(link->isConnected());
        const QString before = link->lines().constFirst().summary();
        runner.notify(QStringLiteral("line/changed"), {{QStringLiteral("line"), FakeRunner::line(QStringLiteral("unauthenticated"))}});
        QTRY_VERIFY(link->lines().constFirst().needsLogin());

        // Assert
        QCOMPARE(link->name(), QStringLiteral("Clu"));
        QCOMPARE(link->version(), QStringLiteral("1.0"));
        QCOMPARE(before, QStringLiteral("Logged in"));
        QCOMPARE(link->lines().constFirst().summary(), QStringLiteral("Not logged in"));
        link->stop();
    }

    void aRunnerThatGoesAwayIsConnectedAgain() {
        // Arrange
        FakeRunner runner;
        const RunnerLink::Ptr link = runner.link(false);
        link->start();
        QTRY_VERIFY(link->isConnected());

        // Act
        runner.notify(QStringLiteral("connection/closing"), {{QStringLiteral("reason"), QStringLiteral("runnerStopping")}});
        QTest::qWait(10);
        runner.transport->close();

        // Assert
        QTRY_COMPARE(link->status(), RunnerLink::Status::Unreachable);
        QTRY_VERIFY(link->isConnected());
        QCOMPARE(runner.connections, 2);
        link->stop();
    }

    void aRunnerThatRevokedThisDeviceIsNotTriedAgain() {
        // Arrange
        FakeRunner runner;
        const RunnerLink::Ptr link = runner.link(false);
        link->start();
        QTRY_VERIFY(link->isConnected());

        // Act
        runner.notify(QStringLiteral("connection/closing"), {{QStringLiteral("reason"), QStringLiteral("revoked")}});
        QTest::qWait(10);
        runner.transport->close();

        // Assert
        QTRY_COMPARE(link->status(), RunnerLink::Status::Refused);
        QTest::qWait(1300);
        QCOMPARE(runner.connections, 1);
        QVERIFY(!link->connection());
    }

    void aChangedKeyOrARefusedSignInIsNotTriedAgain() {
        const Failure changedKey{.kind = Failure::Kind::WrongKey, .message = {}, .data = {}};
        const Failure refusedSignIn{
            .kind = Failure::Kind::Refused, .code = ErrorCode::signInFailed, .message = QStringLiteral("no"), .data = {}};
        for (const Failure& failure : {changedKey, refusedSignIn}) {
            // Arrange
            FakeRunner runner;
            runner.away = failure;
            const RunnerLink::Ptr link = runner.link(false);

            // Act
            link->start();

            // Assert
            QTRY_COMPARE(link->status(), RunnerLink::Status::Refused);
            QVERIFY(link->statusDetail().contains(QStringLiteral("Pair with it again")));
            QTest::qWait(1300);
            QCOMPARE(runner.connections, 1);
        }
    }

    void anotherProtocolVersionSaysWhichSideToUpdate() {
        // Arrange
        FakeRunner runner;
        runner.answers.insert(QStringLiteral("hello"),
                              FakeRunner::result({{QStringLiteral("protocolVersion"), 2}, {QStringLiteral("signedIn"), true}}));
        const RunnerLink::Ptr link = runner.link(false);

        // Act
        link->start();

        // Assert
        QTRY_COMPARE(link->status(), RunnerLink::Status::Incompatible);
        QVERIFY(link->statusDetail().contains(QStringLiteral("Update Trestle here")));
        link->stop();
    }

    void aLoginsPromptThatArrivesBeforeItsIdIsKept() {
        // Arrange
        FakeRunner runner;
        runner.answers.insert(QStringLiteral("line/login/start"), {});
        const RunnerLink::Ptr link = runner.link(true);
        link->start();
        QTRY_VERIFY(link->isConnected());

        // Act
        link->startLogin(claude);
        runner.notify(loginPrompt, promptFor(QStringLiteral("l_1"), QStringLiteral("https://claude.ai/login?a=1"), true));
        runner.notify(loginPrompt, promptFor(QStringLiteral("l_0"), QString(), false));
        QTest::qWait(20);
        const qsizetype early = link->login()->steps().size();
        runner.transport->deliver({{QStringLiteral("id"), runner.asked.constLast().value(u"id")},
                                   {QStringLiteral("result"), QJsonObject{{QStringLiteral("loginId"), QStringLiteral("l_1")}}}});
        QTRY_COMPARE(link->login()->steps().size(), 1);
        const bool expectedInput = link->login()->expectsInput();
        link->sendLoginInput(QStringLiteral(" code \n"));
        runner.notify(QStringLiteral("line/login/finished"),
                      {{QStringLiteral("loginId"), QStringLiteral("l_1")}, {QStringLiteral("outcome"), QStringLiteral("succeeded")}});

        // Assert
        QTRY_COMPARE(link->login()->state(), LineLogin::State::Succeeded);
        QCOMPARE(early, 0);
        QVERIFY(expectedInput);
        QCOMPARE(link->login()->steps().constFirst().url, QStringLiteral("https://claude.ai/login?a=1"));
        QCOMPARE(runner.paramsOf(QStringLiteral("line/login/input")).constFirst().value(u"text").toString(), QStringLiteral("code"));
        link->stop();
    }

    void onlyAWebPageIsOfferedToOpen() {
        for (const char* url : {"file:///etc/passwd", "http://example.com", "javascript:alert(1)", "https://", "not a link"}) {
            // Arrange
            LineLogin login(QStringLiteral("Claude"), QStringLiteral("Clu"));
            login.begin(QStringLiteral("l_1"));

            // Act
            login.receive(
                {.loginId = QStringLiteral("l_1"), .text = QStringLiteral("Go"), .url = QString::fromLatin1(url), .expectsInput = false});

            // Assert
            QVERIFY2(login.steps().constFirst().url.isEmpty(), url);
        }
    }

    void endingALoginCancelsItOnTheRunner() {
        // Arrange
        FakeRunner runner;
        runner.answers.insert(QStringLiteral("line/login/start"), FakeRunner::result({{QStringLiteral("loginId"), QStringLiteral("l_7")}}));
        const RunnerLink::Ptr link = runner.link(true);
        link->start();
        QTRY_VERIFY(link->isConnected());
        link->startLogin(claude);
        QTRY_COMPARE(link->login()->loginId(), QStringLiteral("l_7"));

        // Act
        link->endLogin();

        // Assert
        QCOMPARE(link->login(), nullptr);
        QCOMPARE(runner.paramsOf(QStringLiteral("line/login/cancel")).constFirst().value(u"loginId").toString(), QStringLiteral("l_7"));
        link->stop();
    }

    void aHarnessUpdateSaysAPersonChoseItAndShowsWhatItSaid() {
        // Arrange
        FakeRunner runner;
        const QJsonObject harness{{QStringLiteral("version"), QStringLiteral("1.0")},
                                  {QStringLiteral("latest"), QStringLiteral("1.1")},
                                  {QStringLiteral("updatable"), true}};
        runner.answers.insert(
            QStringLiteral("lines/list"),
            FakeRunner::result({{QStringLiteral("lines"), QJsonArray{FakeRunner::line(QStringLiteral("authenticated"), harness)}}}));
        runner.answers.insert(QStringLiteral("line/harness/update"),
                              FakeRunner::error(ErrorCode::harnessUpdateFailed, QStringLiteral("It failed"),
                                                {{QStringLiteral("output"), QStringLiteral("use pacman")}}));
        const RunnerLink::Ptr link = runner.link(true);
        link->start();
        QTRY_VERIFY(link->isConnected());

        // Act
        const bool couldUpdate = link->lines().constFirst().canUpdateHarness();
        link->updateHarness(claude);
        const bool wasUpdating = link->lines().constFirst().isUpdatingHarness();

        // Assert
        QTRY_VERIFY(link->lines().constFirst().updateFailure().contains(QStringLiteral("use pacman")));
        QVERIFY(couldUpdate && wasUpdating);
        QVERIFY(!link->lines().constFirst().isUpdatingHarness());
        QCOMPARE(runner.paramsOf(QStringLiteral("line/harness/update")).constFirst().value(u"byPerson").toBool(), true);
        link->stop();
    }

    void aRefusedSettingSaysWhyAndLeavesTheRunnersOwn() {
        // Arrange
        FakeRunner runner;
        runner.answers.insert(QStringLiteral("settings/update"), FakeRunner::error(-32602, QStringLiteral("That isn’t an IP address.")));
        const RunnerLink::Ptr link = runner.link(true);
        link->start();
        QTRY_VERIFY(link->isConnected());
        RunnerSettingsForm form;
        form.setLink(link.get());

        // Act
        form.saveNetwork(QStringLiteral("nonsense, 10.0.0.9,"), 4485);

        // Assert
        QTRY_COMPARE(form.failure(), QStringLiteral("That isn’t an IP address."));
        QCOMPARE(form.listenAddresses(), QString());
        QCOMPARE(runner.paramsOf(QStringLiteral("settings/update")).constFirst().value(u"settings").toObject(),
                 (QJsonObject{{QStringLiteral("listenAddresses"), QJsonArray{QStringLiteral("nonsense"), QStringLiteral("10.0.0.9")}}}));
        link->stop();
    }

    void aLinkForgottenWhileConnectingEnds() {
        // Arrange
        FakeRunner runner;
        RunnerLink::Ptr link = runner.link(false);
        const QPointer<RunnerLink> watched = link.get();
        link->start();

        // Act
        link->stop();
        link.reset();

        // Assert
        QTRY_VERIFY(watched.isNull());
    }
};

QTEST_GUILESS_MAIN(RunnerLinkTests)
#include "RunnerLinkTests.moc"
