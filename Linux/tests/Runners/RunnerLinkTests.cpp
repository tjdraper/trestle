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

QJsonObject lineForm(const QString& formId) {
    return {{QStringLiteral("lineId"), claude},
            {QStringLiteral("formId"), formId},
            {QStringLiteral("request"), QJsonObject{{QStringLiteral("mode"), QStringLiteral("form")},
                                                    {QStringLiteral("message"), QStringLiteral("Which workspace?")}}}};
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

    void aRunnerOlderThanNotificationsStillConnects() {
        // Arrange
        FakeRunner runner;
        runner.answers.insert(QStringLiteral("notifications/get"), FakeRunner::error(-32601, QStringLiteral("Method not found")));
        const RunnerLink::Ptr link = runner.link(false);

        // Act
        link->start();

        // Assert
        QTRY_VERIFY(link->isConnected());
        QTRY_VERIFY(link->notifications()->isTooOld());
        QVERIFY(link->notifications()->choices().needsYou);
        link->stop();
    }

    void whetherSomeoneIsAtTheComputerIsSentOnEachConnectionAndAsItChanges() {
        // Arrange
        FakeRunner runner;
        const auto sent = [&runner] {
            QList<bool> values;
            for (const QJsonObject& params : runner.paramsOf(QStringLiteral("notifications/setAtComputer"))) {
                values.append(params.value(u"atComputer").toBool());
            }
            return values;
        };
        const RunnerLink::Ptr link = runner.link(false);
        link->setAtComputer(true);

        // Act
        link->start();
        QTRY_VERIFY(link->isConnected());
        const QList<bool> onConnecting = sent();
        link->setAtComputer(true);
        link->setAtComputer(false);
        const QList<bool> onChanging = sent();
        link->reconnect();
        QTRY_VERIFY(link->isConnected());

        // Assert
        QCOMPARE(onConnecting, QList<bool>{true});
        QCOMPARE(onChanging, (QList<bool>{true, false}));
        QCOMPARE(sent(), (QList<bool>{true, false, false}));
        link->stop();
    }

    void aRunnerOlderThanAtComputerStillConnects() {
        // Arrange
        FakeRunner runner;
        runner.answers.insert(QStringLiteral("notifications/setAtComputer"), FakeRunner::error(-32601, QStringLiteral("Method not found")));
        const RunnerLink::Ptr link = runner.link(false);

        // Act
        link->start();

        // Assert
        QTRY_VERIFY(link->isConnected());
        QTRY_VERIFY(link->notifications()->isLoaded());
        link->stop();
    }

    void aRefusedChoiceIsPutBack() {
        // Arrange
        FakeRunner runner;
        runner.answers.insert(QStringLiteral("notifications/update"), FakeRunner::error(1001, QStringLiteral("Sign in first.")));
        const RunnerLink::Ptr link = runner.link(false);
        link->start();
        QTRY_VERIFY(link->notifications()->isLoaded());

        // Act
        link->notifications()->choose(false, true);
        const bool shownAtOnce = !link->notifications()->needsYou();

        // Assert
        QVERIFY(shownAtOnce);
        QTRY_COMPARE(link->notifications()->failure(), QStringLiteral("Sign in first."));
        QVERIFY(link->notifications()->needsYou());
        QCOMPARE(runner.paramsOf(QStringLiteral("notifications/update")).constFirst(), (QJsonObject{{QStringLiteral("needsYou"), false}}));
        link->stop();
    }

    void aFormOutsideAnySessionIsAnsweredByAPersonAndThenGone() {
        // Arrange
        FakeRunner runner;
        const RunnerLink::Ptr link = runner.link(false);
        link->start();
        QTRY_VERIFY(link->isConnected());
        const QJsonObject request{
            {QStringLiteral("mode"), QStringLiteral("form")},
            {QStringLiteral("message"), QStringLiteral("Which workspace?")},
            {QStringLiteral("requestedSchema"),
             QJsonObject{{QStringLiteral("type"), QStringLiteral("object")},
                         {QStringLiteral("properties"),
                          QJsonObject{{QStringLiteral("name"), QJsonObject{{QStringLiteral("type"), QStringLiteral("string")}}}}}}}};
        runner.notify(
            QStringLiteral("form/requested"),
            {{QStringLiteral("lineId"), claude}, {QStringLiteral("formId"), QStringLiteral("fm_1")}, {QStringLiteral("request"), request}});
        QTRY_COMPARE(link->lineForms()->forms().size(), 1);
        LineForm* form = link->lineForms()->forms().constFirst();

        // Act
        form->skip();

        // Assert
        QCOMPARE(form->lineName(), QStringLiteral("Claude"));
        QTRY_VERIFY(link->lineForms()->forms().isEmpty());
        const QJsonObject sent = runner.paramsOf(QStringLiteral("form/answer")).constFirst();
        QCOMPARE(sent.value(u"formId").toString(), QStringLiteral("fm_1"));
        QCOMPARE(sent.value(u"byPerson").toBool(), true);
        QCOMPARE(sent.value(u"response").toObject().value(u"action").toString(), QStringLiteral("decline"));
        link->stop();
    }

    void aFormAnsweredElsewhereIsGone() {
        // Arrange
        FakeRunner runner;
        runner.answers.insert(QStringLiteral("form/answer"), FakeRunner::error(1013, QStringLiteral("Another device answered first.")));
        const RunnerLink::Ptr link = runner.link(false);
        link->start();
        QTRY_VERIFY(link->isConnected());
        const QJsonObject asked{{QStringLiteral("lineId"), claude},
                                {QStringLiteral("formId"), QStringLiteral("fm_2")},
                                {QStringLiteral("request"), QJsonObject{{QStringLiteral("mode"), QStringLiteral("url")},
                                                                        {QStringLiteral("url"), QStringLiteral("http://example.com")}}}};
        runner.notify(QStringLiteral("form/requested"), asked);
        QTRY_COMPARE(link->lineForms()->forms().size(), 1);

        // Act
        const QString url = link->lineForms()->forms().constFirst()->url();
        link->lineForms()->forms().constFirst()->skip();

        // Assert
        QCOMPARE(url, QString());
        QTRY_VERIFY(link->lineForms()->forms().isEmpty());
        link->stop();
    }

    void formsAnsweredWhileAwayAreGoneAndOnesStillWaitingKeepTheirAnswers() {
        // Arrange
        FakeRunner runner;
        const RunnerLink::Ptr link = runner.link(false);
        link->start();
        QTRY_VERIFY(link->isConnected());
        runner.notify(QStringLiteral("form/requested"), lineForm(QStringLiteral("fm_1")));
        runner.notify(QStringLiteral("form/requested"), lineForm(QStringLiteral("fm_2")));
        QTRY_COMPARE(link->lineForms()->forms().size(), 2);
        const LineForm* waiting = link->lineForms()->forms().constLast();
        const QSignalSpy settled(link->lineForms(), &LineForms::settled);
        const QSignalSpy asked(link->lineForms(), &LineForms::asked);
        runner.answers.insert(QStringLiteral("lineForms/list"),
                              FakeRunner::result({{QStringLiteral("forms"),
                                                   QJsonArray{lineForm(QStringLiteral("fm_2")), lineForm(QStringLiteral("fm_3"))}}}));

        // Act
        runner.transport->close();
        QTRY_VERIFY(!link->isConnected());
        QTRY_VERIFY(link->isConnected());

        // Assert
        const QList<LineForm*> forms = link->lineForms()->forms();
        QCOMPARE(forms.size(), 2);
        QCOMPARE(forms.constFirst(), waiting);
        QCOMPARE(forms.constLast()->formId(), QStringLiteral("fm_3"));
        QCOMPARE(settled.size(), 1);
        QCOMPARE(settled.constFirst().constFirst().toString(), QStringLiteral("fm_1"));
        QVERIFY(asked.isEmpty());
        link->stop();
    }

    void aRunnerOlderThanTheListOfFormsKeepsTheOnesItSent() {
        // Arrange
        FakeRunner runner;
        runner.answers.insert(QStringLiteral("lineForms/list"),
                              FakeRunner::error(ErrorCode::methodNotFound, QStringLiteral("There's no such method.")));
        const RunnerLink::Ptr link = runner.link(false);
        link->start();
        QTRY_VERIFY(link->isConnected());
        runner.notify(QStringLiteral("form/requested"), lineForm(QStringLiteral("fm_1")));
        QTRY_COMPARE(link->lineForms()->forms().size(), 1);

        // Act
        runner.transport->close();
        QTRY_VERIFY(!link->isConnected());
        QTRY_VERIFY(link->isConnected());

        // Assert
        QCOMPARE(runner.paramsOf(QStringLiteral("lineForms/list")).size(), 2);
        QCOMPARE(link->lineForms()->forms().size(), 1);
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
