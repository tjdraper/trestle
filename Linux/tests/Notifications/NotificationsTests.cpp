#include "../Runners/EmptyKeyring.h"
#include "../Runners/FakeRunner.h"
#include "Notifications/PushHolding.h"
#include "Notifications/PushKeyForm.h"
#include "Notifications/SessionAlerts.h"

#include <QSignalSpy>
#include <QTemporaryDir>
#include <QtTest>

namespace {

const QString waiting = QStringLiteral("waitingOnPerson");
const QString running = QStringLiteral("running");

// The app's alerts over one runner in memory, connected, with one session of `state`.
struct Watched {
    explicit Watched(FakeRunner& runner, const QString& state = running)
        : runners(keyring, runner.link(true)),
          alerts(runners, [this](const SessionReference& reference) { return reading.contains(reference.key()); }),
          shown(&alerts, &SessionAlerts::shown), withdrawn(&alerts, &SessionAlerts::withdrawn), m_runner(runner) {
        runner.lists({FakeRunner::session(QStringLiteral("one"), {{QStringLiteral("state"), state}})});
    }

    [[nodiscard]] bool connect() {
        alerts.start();
        runners.start();
        return QTest::qWaitFor([this] { return runners.local()->isConnected() && runners.local()->notifications()->isLoaded(); });
    }
    void change(const QJsonObject& fields) const {
        m_runner.notify(QStringLiteral("sessions/changed"),
                        {{QStringLiteral("changed"), QJsonArray{FakeRunner::session(QStringLiteral("one"), fields)}}});
    }

    EmptyKeyring keyring{};
    RunnersStore runners;
    QSet<QString> reading;
    SessionAlerts alerts;
    QSignalSpy shown;
    QSignalSpy withdrawn;

private:
    FakeRunner& m_runner;
};

const QString sessionKey = QStringLiteral("fake|claude:one");

} // namespace

class NotificationsTests : public QObject {
    Q_OBJECT

private slots:
    void aSessionThatAsksForAPersonNotifies() {
        // Arrange
        FakeRunner runner;
        Watched watched(runner);
        QVERIFY(watched.connect());

        // Act
        watched.change({{QStringLiteral("state"), waiting}});

        // Assert
        QTRY_COMPARE(watched.shown.size(), 1);
        QCOMPARE(watched.shown.constFirst().at(0).toString(), sessionKey);
        QCOMPARE(watched.shown.constFirst().at(1).toString(), QStringLiteral("one"));
        QCOMPARE(watched.shown.constFirst().at(2).toString(), QStringLiteral("Needs you · Clu"));
    }

    void pushesAreHeldWhileInUseUnlessThatsTurnedOffWhichIsKept() {
        // Arrange
        const QTemporaryDir folder;
        QSettings settings(folder.filePath(QStringLiteral("settings.conf")), QSettings::IniFormat);
        PushHolding holding(settings);
        QList<bool> told;
        connect(&holding, &PushHolding::changed, this, [&told](bool isHolding) { told.append(isHolding); });

        // Act
        holding.setInUse(true);
        holding.setOn(false);
        holding.setInUse(false);
        holding.setInUse(true);
        const bool isKeptOff = !PushHolding(settings).isOn();
        holding.setOn(true);
        holding.setInUse(false);

        // Assert
        QCOMPARE(told, (QList<bool>{true, false, true, false}));
        QVERIFY(isKeptOff);
    }

    void aSessionAPersonIsReadingDoesNotNotify() {
        // Arrange
        FakeRunner runner;
        Watched watched(runner);
        watched.reading.insert(sessionKey);
        QVERIFY(watched.connect());

        // Act
        watched.change({{QStringLiteral("state"), waiting}});
        QTest::qWait(50);

        // Assert
        QVERIFY(watched.shown.isEmpty());
    }

    void whatATerminalShowsInsteadDoesNotNotify() {
        // Arrange
        FakeRunner runner;
        runner.answers.insert(QStringLiteral("notifications/shouldShow"), FakeRunner::result({{QStringLiteral("show"), false}}));
        Watched watched(runner);
        QVERIFY(watched.connect());

        // Act
        watched.change({{QStringLiteral("state"), waiting}});
        QTRY_COMPARE(runner.paramsOf(QStringLiteral("notifications/shouldShow")).size(), 1);
        QTest::qWait(50);

        // Assert
        QVERIFY(watched.shown.isEmpty());
        const QJsonObject asked{{QStringLiteral("kind"), QStringLiteral("needsYou")}, {QStringLiteral("sessionId"), QStringLiteral("claude:one")}};
        QCOMPARE(runner.paramsOf(QStringLiteral("notifications/shouldShow")).constFirst(), asked);
    }

    void aKindTurnedOffDoesNotNotify() {
        // Arrange
        FakeRunner runner;
        runner.answers.insert(QStringLiteral("notifications/get"), FakeRunner::result(FakeRunner::notifications(false, true)));
        Watched watched(runner);
        QVERIFY(watched.connect());

        // Act
        watched.change({{QStringLiteral("state"), waiting}});
        QTest::qWait(50);

        // Assert
        QVERIFY(watched.shown.isEmpty());
    }

    void aTurnThatEndsUnreadNotifiesAndIsWithdrawnOnceRead() {
        // Arrange
        FakeRunner runner;
        Watched watched(runner);
        QVERIFY(watched.connect());

        // Act
        watched.change({{QStringLiteral("state"), QStringLiteral("idle")}, {QStringLiteral("unread"), true}});
        QTRY_COMPARE(watched.shown.size(), 1);
        watched.change({{QStringLiteral("state"), QStringLiteral("idle")}, {QStringLiteral("unread"), false}});

        // Assert
        QCOMPARE(watched.shown.constFirst().at(2).toString(), QStringLiteral("Finished · Clu"));
        QTRY_COMPARE(watched.withdrawn.size(), 1);
        QCOMPARE(watched.withdrawn.constFirst().at(0).toString(), sessionKey);
    }

    void whatChangedBeforeConnectingDoesNotNotify() {
        // Arrange
        FakeRunner runner;
        Watched watched(runner, waiting);

        // Act
        QVERIFY(watched.connect());
        QTest::qWait(50);

        // Assert
        QVERIFY(watched.shown.isEmpty());
    }

    void choosingANotificationOpensItsSession() {
        // Arrange
        FakeRunner runner;
        Watched watched(runner);
        QVERIFY(watched.connect());
        watched.change({{QStringLiteral("state"), waiting}});
        QTRY_COMPARE(watched.shown.size(), 1);
        QSignalSpy chosen(&watched.alerts, &SessionAlerts::sessionChosen);

        // Act
        watched.alerts.choose(sessionKey, QStringLiteral("token"));
        watched.alerts.choose(QStringLiteral("never shown"), {});

        // Assert
        QCOMPARE(chosen.size(), 1);
        const auto reference = chosen.constFirst().at(0).value<SessionReference>();
        QCOMPARE(reference.sessionId, QStringLiteral("claude:one"));
        QCOMPARE(chosen.constFirst().at(1).toString(), QStringLiteral("token"));
    }

    void aFormOutsideAnySessionNotifiesUntilItIsAnswered() {
        // Arrange
        FakeRunner runner;
        Watched watched(runner);
        QVERIFY(watched.connect());
        QSignalSpy chosen(&watched.alerts, &SessionAlerts::formChosen);
        const QJsonObject form{{QStringLiteral("lineId"), QStringLiteral("claude")},
                               {QStringLiteral("formId"), QStringLiteral("fm_1")},
                               {QStringLiteral("request"), QJsonObject{{QStringLiteral("mode"), QStringLiteral("url")},
                                                                       {QStringLiteral("url"), QStringLiteral("https://example.com")}}}};

        // Act
        runner.notify(QStringLiteral("form/requested"), form);
        QTRY_COMPARE(watched.shown.size(), 1);
        watched.alerts.choose(watched.shown.constFirst().at(0).toString(), {});
        runner.notify(QStringLiteral("form/resolved"), {{QStringLiteral("lineId"), QStringLiteral("claude")},
                                                        {QStringLiteral("formId"), QStringLiteral("fm_1")},
                                                        {QStringLiteral("completed"), true}});

        // Assert
        QCOMPARE(watched.shown.constFirst().at(1).toString(), QStringLiteral("Claude"));
        QCOMPARE(chosen.size(), 1);
        QCOMPARE(chosen.constFirst().at(0).toString(), QStringLiteral("fake"));
        QTRY_COMPARE(watched.withdrawn.size(), 1);
    }

    void applesKeyFileNameGivesItsId() {
        QCOMPARE(PushKeyForm::keyIdFromName(QStringLiteral("AuthKey_ABC123DEFG.p8")), QStringLiteral("ABC123DEFG"));
        QCOMPARE(PushKeyForm::keyIdFromName(QStringLiteral("AuthKey_ABC123DEFG (1).p8")), QStringLiteral("ABC123DEFG"));
        QCOMPARE(PushKeyForm::keyIdFromName(QStringLiteral("AuthKey_ABC123DEFGH.p8")), QString());
        QCOMPARE(PushKeyForm::keyIdFromName(QStringLiteral("key.p8")), QString());
    }
};

QTEST_GUILESS_MAIN(NotificationsTests)
#include "NotificationsTests.moc"
