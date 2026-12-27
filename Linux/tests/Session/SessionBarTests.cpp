#include "LongSession.h"
#include "Session/Bar/SessionBar.h"

namespace {

QJsonObject named(const QString& key, const QJsonObject& fields) {
    QJsonObject params = fields;
    params.insert(u"sessionId", LongSession::id());
    params.insert(u"position", QString(QStringLiteral("s1:") + key));
    return params;
}

QJsonObject option(const QString& id, const QString& kind) {
    return {{QStringLiteral("optionId"), id}, {QStringLiteral("name"), id.toUpper()}, {QStringLiteral("kind"), kind}};
}

QJsonObject permission(const QString& id) {
    const QJsonObject call{{QStringLiteral("title"), QStringLiteral("Remove the build")},
                           {QStringLiteral("kind"), QStringLiteral("execute")},
                           {QStringLiteral("rawInput"), QJsonObject{{QStringLiteral("command"), QStringLiteral("rm -rf build")}}}};
    const QJsonArray options{
        option(QStringLiteral("always"), QStringLiteral("allow_always")), option(QStringLiteral("allow"), QStringLiteral("allow_once")),
        option(QStringLiteral("never"), QStringLiteral("reject_always")), option(QStringLiteral("reject"), QStringLiteral("reject_once"))};
    return named(id, {{QStringLiteral("permissionId"), id},
                      {QStringLiteral("request"), QJsonObject{{QStringLiteral("toolCall"), call}, {QStringLiteral("options"), options}}}});
}

QJsonObject form(const QString& id) {
    const auto choice = [](const QString& value) { return QJsonObject{{QStringLiteral("const"), value}}; };
    const QJsonObject properties{
        {QStringLiteral("question_2"),
         QJsonObject{{QStringLiteral("description"), QStringLiteral("Which color?")},
                     {QStringLiteral("oneOf"), QJsonArray{choice(QStringLiteral("red")), choice(QStringLiteral("blue"))}}}},
        {QStringLiteral("question_2_custom"), QJsonObject{{QStringLiteral("type"), QStringLiteral("string")}}},
        {QStringLiteral("question_10"), QJsonObject{{QStringLiteral("type"), QStringLiteral("integer")}}}};
    const QJsonObject schema{{QStringLiteral("properties"), properties},
                             {QStringLiteral("required"), QJsonArray{QStringLiteral("question_10")}}};
    return named(id,
                 {{QStringLiteral("formId"), id}, {QStringLiteral("request"), QJsonObject{{QStringLiteral("requestedSchema"), schema}}}});
}

} // namespace

class SessionBarTests : public QObject {
    Q_OBJECT

private slots:
    void aPersonsAnswerIsMarkedAsTheirsAndTakesTheRequestAway() {
        // Arrange
        LongSession session;
        QVERIFY(session.open());
        SessionBar bar(*session.follower);
        session.runner.notify(QStringLiteral("permission/requested"), permission(QStringLiteral("pr_1")));
        QTRY_COMPARE(bar.shows(), SessionBar::Shows::Permission);
        const QString command = bar.input();
        const QList<PermissionOption> options = bar.options();

        // Act
        bar.answerPermission(QStringLiteral("allow"));
        QTRY_COMPARE(session.runner.paramsOf(QStringLiteral("permission/answer")).size(), 1);
        session.runner.notify(
            QStringLiteral("permission/resolved"),
            named(QStringLiteral("2"), {{QStringLiteral("permissionId"), QStringLiteral("pr_1")},
                                        {QStringLiteral("answeredBy"), QJsonObject{{QStringLiteral("name"), QStringLiteral("Clu")}}}}));

        // Assert: answered here, so no note says another device did.
        QTRY_COMPARE(bar.shows(), SessionBar::Shows::Nothing);
        QCOMPARE(command, QStringLiteral("rm -rf build"));
        QVERIFY(options.at(0).isDefault && options.at(2).isCancel && !options.at(1).isDefault);
        const QJsonObject answer = session.runner.paramsOf(QStringLiteral("permission/answer")).constFirst();
        QVERIFY(answer.value(u"byPerson").toBool());
        QCOMPARE(answer.value(u"outcome").toObject().value(u"optionId").toString(), QStringLiteral("allow"));
    }

    void anAnswerFromAnotherDeviceLeavesANote() {
        // Arrange
        LongSession session;
        QVERIFY(session.open());
        SessionBar bar(*session.follower);
        session.runner.notify(QStringLiteral("permission/requested"), permission(QStringLiteral("pr_1")));
        QTRY_COMPARE(bar.count(), 1);

        // Act
        session.runner.notify(
            QStringLiteral("permission/resolved"),
            named(QStringLiteral("2"), {{QStringLiteral("permissionId"), QStringLiteral("pr_1")},
                                        {QStringLiteral("outcome"), QJsonObject{{QStringLiteral("optionId"), QStringLiteral("allow")}}},
                                        {QStringLiteral("answeredBy"), QJsonObject{{QStringLiteral("name"), QStringLiteral("iPhone")}}}}));

        // Assert
        QTRY_COMPARE(bar.shows(), SessionBar::Shows::AnsweredElsewhere);
        QCOMPARE(bar.note(), QStringLiteral("Answered on iPhone: ALLOW"));
        QVERIFY(session.runner.paramsOf(QStringLiteral("permission/answer")).isEmpty());
    }

    void anImportedSessionSaysItCantGoOn() {
        // Arrange
        LongSession session;
        session.runner.lists({FakeRunner::session(QStringLiteral("long"), {{QStringLiteral("importedFrom"), QStringLiteral("Amp")}})});
        QVERIFY(session.open());

        // Act
        const SessionBar bar(*session.follower);

        // Assert
        QTRY_COMPARE(bar.shows(), SessionBar::Shows::Imported);
        QCOMPARE(bar.importedFrom(), QStringLiteral("Amp"));
    }

    void aFormAsksItsQuestionsInOrderAndSubmitsOnceTheyreAnswered() {
        // Arrange
        LongSession session;
        QVERIFY(session.open());
        SessionBar bar(*session.follower);
        session.runner.notify(QStringLiteral("form/requested"), form(QStringLiteral("f_1")));
        QTRY_COMPARE(bar.shows(), SessionBar::Shows::Form);
        FormAnswers* answers = bar.answers();

        // Act
        bar.submitForm();
        const bool submittedEarly = !session.runner.paramsOf(QStringLiteral("form/answer")).isEmpty();
        answers->pick(0, 1);
        answers->chooseOther(0);
        answers->setOtherText(0, QStringLiteral(" green "));
        answers->type(1, QStringLiteral("7"));
        bar.submitForm();
        QTRY_COMPARE(session.runner.paramsOf(QStringLiteral("form/answer")).size(), 1);

        // Assert
        QVERIFY(!submittedEarly);
        QCOMPARE(answers->questions().size(), 2);
        QCOMPARE(answers->questions().at(0).text, QStringLiteral("Which color?"));
        QCOMPARE(answers->summary(0), QStringLiteral("green"));
        const QJsonObject answer = session.runner.paramsOf(QStringLiteral("form/answer")).constFirst();
        QVERIFY(answer.value(u"byPerson").toBool());
        const QJsonObject expected{{QStringLiteral("question_2_custom"), QStringLiteral("green")}, {QStringLiteral("question_10"), 7}};
        QCOMPARE(answer.value(u"response").toObject().value(u"content").toObject(), expected);
    }

    void onlyAWebPageIsOpenedForAUrlForm() {
        // Arrange
        LongSession session;
        QVERIFY(session.open());
        SessionBar bar(*session.follower);
        const QJsonObject request{{QStringLiteral("mode"), QStringLiteral("url")},
                                  {QStringLiteral("url"), QStringLiteral("file:///etc/passwd")}};
        session.runner.notify(
            QStringLiteral("form/requested"),
            named(QStringLiteral("1"), {{QStringLiteral("formId"), QStringLiteral("f_1")}, {QStringLiteral("request"), request}}));
        QTRY_COMPARE(bar.shows(), SessionBar::Shows::UrlForm);

        // Act
        bar.openUrl();

        // Assert
        QVERIFY(bar.url().isEmpty());
        QVERIFY(session.runner.paramsOf(QStringLiteral("form/answer")).isEmpty());
    }

    void aTerminalsSessionIsTakenOverOnlyOnceItLetsGo() {
        // Arrange
        LongSession session;
        QVERIFY(session.open());
        SessionBar bar(*session.follower);
        session.runner.answers.insert(QStringLiteral("session/takeOver"), FakeRunner::error(1012, QStringLiteral("A terminal has it.")));
        session.runner.notify(QStringLiteral("session/state"), {{QStringLiteral("sessionId"), LongSession::id()},
                                                                {QStringLiteral("state"), QStringLiteral("heldByTerminal")},
                                                                {QStringLiteral("canTakeOver"), true}});
        QTRY_COMPARE(bar.shows(), SessionBar::Shows::Terminal);

        // Act
        bar.takeOver();

        // Assert
        QTRY_VERIFY(bar.failure().contains(QStringLiteral("Quit Claude in the terminal")));
        QVERIFY(!session.follower->isOpenInLine());
    }

    void aPromptThatNeedsALoginOffersIt() {
        // Arrange
        LongSession session;
        QVERIFY(session.open());
        SessionBar bar(*session.follower);

        // Act
        session.runner.notify(QStringLiteral("session/state"), {{QStringLiteral("sessionId"), LongSession::id()},
                                                                {QStringLiteral("state"), QStringLiteral("idle")},
                                                                {QStringLiteral("error"), QJsonObject{{QStringLiteral("code"), 1023}}}});

        // Assert
        QTRY_COMPARE(bar.shows(), SessionBar::Shows::LoginNeeded);
        bar.logIn();
        QTRY_COMPARE(session.runner.paramsOf(QStringLiteral("line/login/start")).size(), 1);
        QCOMPARE(bar.shows(), SessionBar::Shows::Login);
    }
};

QTEST_MAIN(SessionBarTests)
#include "SessionBarTests.moc"
