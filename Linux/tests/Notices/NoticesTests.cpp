#include "../Runners/EmptyKeyring.h"
#include "../Runners/FakeRunner.h"
#include "Launcher/LauncherEntry.h"
#include "Notices/NoticesStore.h"
#include "Notices/RunnerNotices.h"
#include "Runners/RunnersStore.h"
#include "Runners/ThisComputer/LocalRunnerService.h"
#include "Runners/ThisComputer/RunnerLeftBehind.h"

#include <QDir>
#include <QFile>
#include <QSettings>
#include <QTemporaryDir>
#include <QtTest>

#include <algorithm>
#include <memory>

namespace {

const QString systemdOn = QStringLiteral("printf 'ActiveState=active\\nUnitFileState=enabled\\n'");
const QString systemdOff = QStringLiteral("printf 'ActiveState=inactive\\nUnitFileState=\\n'");

// A stand-in for a program, so no test touches the user's systemd or runner.
QString script(const QTemporaryDir& folder, const QString& name, const QString& body) {
    const QString path = folder.filePath(name);
    QFile file(path);
    if (file.open(QIODevice::WriteOnly)) {
        file.write("#!/bin/sh\n" + body.toUtf8() + '\n');
        file.close();
        file.setPermissions(QFile::ReadOwner | QFile::WriteOwner | QFile::ExeOwner);
    }
    return path;
}

QString in(const QDateTime& time) {
    return time.toString(Qt::ISODate);
}

// The notices over this computer's runner, in memory, at a time the test sets.
struct Watched {
    explicit Watched(FakeRunner& runner, const QString& systemctl = systemdOn, bool appUpdatesItself = true)
        : service({.systemctl = script(folder, QStringLiteral("systemctl"), systemctl),
                   .trestle = script(folder, QStringLiteral("trestle"), QStringLiteral("exit 0")),
                   .copyFrom = {},
                   .copyTo = {}}),
          runners(keyring, runner.link(true)), leftBehind(service, *runners.local(), QStringLiteral("1.0")),
          settings(folder.filePath(QStringLiteral("settings.ini")), QSettings::IniFormat),
          launcher({.appImage = {}, .carried = {}, .userData = {}, .systemData = {}}, settings),
          store(
              std::make_unique<NoticesStore>(runners, service, leftBehind, launcher, settings, appUpdatesItself, [this] { return now; })) {}

    [[nodiscard]] bool start() {
        QCoro::waitFor(service.check());
        runners.start();
        return QTest::qWaitFor([this] { return runners.local()->status() != RunnerLink::Status::Connecting; });
    }
    [[nodiscard]] std::optional<Notice> notice(const QString& noticeId) const {
        const QList<Notice> notices = store->notices();
        const auto found = std::ranges::find(notices, noticeId, &Notice::noticeId);
        return found == notices.end() ? std::nullopt : std::optional(*found);
    }
    [[nodiscard]] bool shows(const QString& noticeId) const {
        return QTest::qWaitFor([this, noticeId] { return notice(noticeId).has_value(); });
    }

    QTemporaryDir folder;
    QDateTime now = QDateTime::currentDateTimeUtc();
    EmptyKeyring keyring{};
    LocalRunnerService service;
    RunnersStore runners;
    RunnerLeftBehind leftBehind;
    QSettings settings;
    LauncherEntry launcher;
    std::unique_ptr<NoticesStore> store;
};

QJsonObject lines(const QJsonObject& line) {
    return FakeRunner::result({{QStringLiteral("lines"), QJsonArray{line}}});
}

QJsonObject runnerStatus(int failures, const QDateTime& latest) {
    return {{QStringLiteral("name"), QStringLiteral("Clu")},
            {QStringLiteral("version"), QStringLiteral("1.0")},
            {QStringLiteral("os"), QStringLiteral("Linux")},
            {QStringLiteral("pairingFailures"),
             QJsonObject{{QStringLiteral("count"), failures}, {QStringLiteral("latest"), in(latest)}}}};
}

} // namespace

class NoticesTests : public QObject {
    Q_OBJECT

private slots:
    void aNewerHarnessShowsWithAButtonThatUpdatesIt() {
        // Arrange
        FakeRunner runner;
        runner.answers.insert(QStringLiteral("lines/list"),
                              lines(FakeRunner::line(QStringLiteral("authenticated"),
                                                     {{QStringLiteral("version"), QStringLiteral("2.1.300")},
                                                      {QStringLiteral("latest"), QStringLiteral("2.1.400")},
                                                      {QStringLiteral("updatable"), true}})));
        Watched watched(runner);
        QVERIFY(watched.start());
        QVERIFY(watched.shows(QStringLiteral("fake/claude/update")));
        const Notice update = *watched.notice(QStringLiteral("fake/claude/update"));

        // Act
        const NoticesStore::Shows shows = watched.store->perform(update.actions.constFirst());

        // Assert
        QCOMPARE(update.title, QStringLiteral("Claude 2.1.400 is available on Clu"));
        QCOMPARE(update.actions.constFirst().kind, NoticeAction::Kind::UpdateHarness);
        QCOMPARE(shows, NoticesStore::Shows::Nothing);
        QTRY_COMPARE(runner.paramsOf(QStringLiteral("line/harness/update")).size(), 1);
        QCOMPARE(runner.paramsOf(QStringLiteral("line/harness/update")).constFirst().value(u"lineId").toString(), QStringLiteral("claude"));
    }

    void aUsageLimitShowsUntilItResets() {
        // Arrange
        FakeRunner runner;
        const QDateTime resets = QDateTime::currentDateTimeUtc().addSecs(3600);
        QJsonObject line = FakeRunner::line(QStringLiteral("authenticated"));
        line.insert(QStringLiteral("quota"),
                    QJsonObject{{QStringLiteral("pools"),
                                 QJsonArray{QJsonObject{{QStringLiteral("poolId"), QStringLiteral("week")},
                                                        {QStringLiteral("state"), QStringLiteral("exhausted")},
                                                        {QStringLiteral("meters"),
                                                         QJsonArray{QJsonObject{{QStringLiteral("meterId"), QStringLiteral("week")},
                                                                                {QStringLiteral("label"), QStringLiteral("Weekly limit")},
                                                                                {QStringLiteral("resetsAt"), in(resets)},
                                                                                {QStringLiteral("status"), QStringLiteral("exceeded")}}}}}}}});
        runner.answers.insert(QStringLiteral("lines/list"), lines(line));
        Watched watched(runner);
        QVERIFY(watched.start());
        QVERIFY(watched.shows(QStringLiteral("fake/claude/quota/week")));
        const Notice limit = *watched.notice(QStringLiteral("fake/claude/quota/week"));

        // Act
        watched.now = resets.addSecs(60);
        watched.store->refresh();

        // Assert
        QCOMPARE(limit.title, QStringLiteral("Claude on Clu reached its weekly limit"));
        QVERIFY(limit.detail.contains(RunnerNotices::when(resets, QDateTime::currentDateTimeUtc())));
        QVERIFY(!watched.notice(QStringLiteral("fake/claude/quota/week")));
    }

    void failedPairingAttemptsShowUntilDismissedAndAgainAfterANewOne() {
        // Arrange
        FakeRunner runner;
        const QDateTime latest = QDateTime::currentDateTimeUtc().addSecs(-600);
        runner.answers.insert(QStringLiteral("runner/status"), FakeRunner::result({{QStringLiteral("runner"), runnerStatus(2, latest)}}));
        Watched watched(runner);
        QVERIFY(watched.start());
        QVERIFY(watched.shows(QStringLiteral("fake/pairing")));
        const Notice failures = *watched.notice(QStringLiteral("fake/pairing"));

        // Act
        watched.store->perform(failures.actions.constLast());
        watched.store = std::make_unique<NoticesStore>(watched.runners, watched.service, watched.leftBehind, watched.launcher,
                                                       watched.settings, true, [&watched] { return watched.now; });
        watched.store->refresh();
        const bool staysDismissed = !watched.notice(QStringLiteral("fake/pairing"));
        runner.notify(QStringLiteral("runner/changed"), {{QStringLiteral("runner"), runnerStatus(3, latest.addSecs(60))}});

        // Assert
        QCOMPARE(failures.title, QStringLiteral("2 pairing attempts on Clu failed"));
        QCOMPARE(failures.actions.constLast().kind, NoticeAction::Kind::DismissPairingFailures);
        QVERIFY(staysDismissed);
        QVERIFY(watched.shows(QStringLiteral("fake/pairing")));
        QCOMPARE(watched.notice(QStringLiteral("fake/pairing"))->title, QStringLiteral("3 pairing attempts on Clu failed"));
    }

    void aPairingAttemptADayOldIsLeftOut() {
        // Arrange
        FakeRunner runner;
        runner.answers.insert(QStringLiteral("runner/status"),
                              FakeRunner::result({{QStringLiteral("runner"), runnerStatus(1, QDateTime::currentDateTimeUtc())}}));
        Watched watched(runner);
        QVERIFY(watched.start());
        QVERIFY(watched.shows(QStringLiteral("fake/pairing")));

        // Act
        watched.now = watched.now.addDays(1).addSecs(60);
        watched.store->refresh();

        // Assert
        QVERIFY(!watched.notice(QStringLiteral("fake/pairing")));
    }

    void aFolderTheRunnerCantOpenShowsWithItsSystemsWords() {
        // Arrange
        FakeRunner runner;
        QJsonObject denied = FakeRunner::project(QStringLiteral("notes"));
        denied.insert(QStringLiteral("access"), QStringLiteral("denied"));
        runner.lists({}, {denied, FakeRunner::project(QStringLiteral("site"))});
        runner.answers.insert(QStringLiteral("runner/status"), FakeRunner::result({{QStringLiteral("runner"),
                                                                                     QJsonObject{{QStringLiteral("name"), QStringLiteral("Clu")},
                                                                                                 {QStringLiteral("os"), QStringLiteral("Linux")}}}}));
        Watched watched(runner);

        // Act
        QVERIFY(watched.start());

        // Assert
        QVERIFY(watched.shows(QStringLiteral("fake/folders/denied")));
        const Notice folders = *watched.notice(QStringLiteral("fake/folders/denied"));
        QCOMPARE(folders.title, QStringLiteral("Sessions on Clu can’t use notes"));
        QVERIFY(!folders.detail.contains(QStringLiteral("macOS")));
        QVERIFY(!watched.notice(QStringLiteral("fake/folders/waiting")));
    }

    void theAppsUpdateComesFirstAndOpensTheUpdateSheet() {
        // Arrange
        FakeRunner runner;
        runner.answers.insert(QStringLiteral("lines/list"), lines(FakeRunner::line(QStringLiteral("unauthenticated"))));
        Watched watched(runner);
        QVERIFY(watched.start());
        QVERIFY(watched.shows(QStringLiteral("fake/claude/login")));

        // Act
        watched.now = watched.now.addSecs(60);
        watched.store->setAppUpdate({.waitingVersion = QStringLiteral("2027.1"), .isInstalling = false, .failure = {}});
        QVERIFY(watched.shows(QStringLiteral("app/update/2027.1")));
        const NoticesStore::Shows shows = watched.store->perform(watched.store->notices().constFirst().actions.constFirst());

        // Assert
        QCOMPARE(watched.store->notices().size(), 2);
        QCOMPARE(watched.store->notices().constFirst().noticeId, QStringLiteral("app/update/2027.1"));
        QCOMPARE(shows, NoticesStore::Shows::UpdateSheet);
    }

    void aTranscriptUnderPartOfItsSandboxShowsHowToFixIt() {
        // Arrange
        FakeRunner runner;
        Watched watched(runner);
        QVERIFY(watched.start());

        // Act
        watched.store->setSandboxPartial(true);
        QVERIFY(watched.shows(QStringLiteral("app/sandbox")));
        const NoticesStore::Shows shows = watched.store->perform(watched.notice(QStringLiteral("app/sandbox"))->actions.constFirst());

        // Assert
        QCOMPARE(shows, NoticesStore::Shows::SandboxSheet);
    }

    void theLauncherIsOfferedUntilAnsweredEitherWay() {
        for (const NoticeAction::Kind answer : {NoticeAction::Kind::AddToLauncher, NoticeAction::Kind::DeclineLauncher}) {
            // Arrange
            FakeRunner runner;
            Watched watched(runner);
            const QString entry = QStringLiteral("carried/applications/trestle.desktop");
            const QString quickLook = QStringLiteral("carried/applications/trestle-quick-look.desktop");
            QVERIFY(QDir().mkpath(watched.folder.filePath(QStringLiteral("carried/applications"))));
            for (const QString& name : {entry, quickLook}) {
                QFile file(watched.folder.filePath(name));
                QVERIFY(file.open(QIODevice::WriteOnly));
                file.write("[Desktop Entry]\nExec=trestle-app\n");
            }
            LauncherEntry launcher({.appImage = watched.folder.filePath(QStringLiteral("Trestle.AppImage")),
                                    .carried = watched.folder.filePath(QStringLiteral("carried")),
                                    .userData = watched.folder.filePath(QStringLiteral("user")),
                                    .systemData = {}},
                                   watched.settings);
            watched.store =
                std::make_unique<NoticesStore>(watched.runners, watched.service, watched.leftBehind, launcher, watched.settings, true);
            QVERIFY(watched.start());
            QVERIFY(watched.shows(QStringLiteral("app/launcher")));
            const QList<NoticeAction> actions = watched.notice(QStringLiteral("app/launcher"))->actions;
            const auto action = std::ranges::find(actions, answer, &NoticeAction::kind);
            QVERIFY(action != actions.end());

            // Act
            const NoticesStore::Shows shows = watched.store->perform(*action);

            // Assert
            QCOMPARE(shows, NoticesStore::Shows::Nothing);
            QTRY_VERIFY(!watched.notice(QStringLiteral("app/launcher")));
            QCOMPARE(launcher.isAdded(), answer == NoticeAction::Kind::AddToLauncher);
            watched.store.reset();
        }
    }

    void aRunnerNotOnAtLoginOffersToTurnItOnInPlaceOfSayingItsUnreachable() {
        // Arrange
        FakeRunner runner;
        runner.away = Failure{.kind = Failure::Kind::Closed, .message = QStringLiteral("no socket"), .data = {}};
        Watched watched(runner, systemdOff);

        // Act
        QVERIFY(watched.start());

        // Assert
        QVERIFY(watched.shows(QStringLiteral("app/service/off")));
        QCOMPARE(watched.notice(QStringLiteral("app/service/off"))->actions.constFirst().kind, NoticeAction::Kind::TurnOnRunner);
        QVERIFY(!watched.notice(QStringLiteral("fake/unreachable")));
        watched.runners.local()->stop();
    }

    void aCopyThatDoesntUpdateItselfOffersNoCheckForUpdates() {
        for (const bool updatesItself : {true, false}) {
            // Arrange
            FakeRunner runner;
            runner.answers.insert(QStringLiteral("hello"),
                                  FakeRunner::result({{QStringLiteral("protocolVersion"), 2}, {QStringLiteral("signedIn"), true}}));
            Watched watched(runner, systemdOn, updatesItself);

            // Act
            QVERIFY(watched.start());

            // Assert
            QVERIFY(watched.shows(QStringLiteral("fake/incompatible")));
            const Notice incompatible = *watched.notice(QStringLiteral("fake/incompatible"));
            QCOMPARE(incompatible.title, QStringLiteral("Trestle needs updating"));
            QCOMPARE(incompatible.actions.size(), updatesItself ? 1 : 0);
            watched.runners.local()->stop();
        }
    }
};

QTEST_GUILESS_MAIN(NoticesTests)
#include "NoticesTests.moc"
