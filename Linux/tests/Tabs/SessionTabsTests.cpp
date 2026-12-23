#include "../Runners/EmptyKeyring.h"
#include "../Runners/FakeRunner.h"
#include "CommandPalette/CommandPalette.h"
#include "NewSession/FolderBrowser.h"
#include "NewSession/TypedPath.h"
#include "Session/Files/FileDownloads.h"
#include "Session/SessionSettings.h"
#include "Shared/JsonFile.h"
#include "Tabs/SessionTabs.h"

#include <QKeyEvent>
#include <QSettings>
#include <QTemporaryDir>
#include <QtTest>

namespace {

const QString sessionEvent = QStringLiteral("session/event");
const QString caughtUp = QStringLiteral("session/caughtUp");

SessionReference session(const QString& id) {
    return {.runnerId = QStringLiteral("fake"), .sessionId = QStringLiteral("claude:") + id};
}

QJsonObject chunk(const QString& id, const QString& position, const QString& kind, const QString& messageId, const QString& text) {
    return {{QStringLiteral("sessionId"), QString(QStringLiteral("claude:") + id)},
            {QStringLiteral("position"), position},
            {QStringLiteral("update"), QJsonObject{{QStringLiteral("sessionUpdate"), kind},
                                                   {QStringLiteral("messageId"), messageId},
                                                   {QStringLiteral("content"), QJsonObject{{QStringLiteral("type"), QStringLiteral("text")},
                                                                                           {QStringLiteral("text"), text}}}}}};
}

// What the follower has of the session, by position.
QStringList positions(const SessionFollower* follower) {
    QStringList found;
    for (const TranscriptEvent& event : follower->transcript().newest().events) {
        found.append(event.value(u"params").toObject().value(u"position").toString());
    }
    return found;
}

// The app's tabs over one runner in memory, whose windows close as soon as they're asked to, as the
// real ones do.
struct Open {
    explicit Open(FakeRunner& runner) : runners(keyring, runner.link(true)), tabs(context(), file()) { closesWindows(); }

    [[nodiscard]] SessionContext context() {
        return {.runners = runners, .settings = settings, .downloads = downloads, .quickLook = quickLook};
    }

    [[nodiscard]] QString file() const { return folder.filePath(QStringLiteral("open-windows.json")); }
    void closesWindows() {
        QObject::connect(&tabs, &QAbstractItemModel::rowsInserted, &tabs, [this] {
            for (WindowTabs* window : tabs.windows()) {
                window->disconnect(&closer);
                QObject::connect(window, &WindowTabs::closeRequested, &closer, [this, window] { tabs.windowClosing(window); });
            }
        });
    }
    [[nodiscard]] bool connect() {
        runners.start();
        return QTest::qWaitFor([this] { return runners.local()->isConnected(); });
    }
    [[nodiscard]] static QStringList keys(const WindowTabs* window) {
        QStringList keys;
        for (const SessionTab* tab : window->tabs()) {
            keys.append(tab->key().section(u':', -1));
        }
        return keys;
    }
    [[nodiscard]] SessionTab* tab(const QString& id) const { return tabs.tab(session(id).key()); }

    QTemporaryDir folder;
    QObject closer;
    EmptyKeyring keyring{};
    RunnersStore runners;
    QSettings store{folder.filePath(QStringLiteral("settings.conf")), QSettings::IniFormat};
    SessionSettings settings{store};
    FileDownloads downloads{folder.filePath(QStringLiteral("downloads"))};
    QuickLook quickLook{downloads};
    SessionTabs tabs;
};

} // namespace

class SessionTabsTests : public QObject {
    Q_OBJECT

private slots:
    void aSessionOpensOnceAfterTheLastTab() {
        // Arrange
        FakeRunner runner;
        Open open(runner);
        open.tabs.restore();

        // Act
        open.tabs.open(session(QStringLiteral("a")));
        open.tabs.open(session(QStringLiteral("b")));
        open.tabs.open(session(QStringLiteral("a")));

        // Assert
        QCOMPARE(open.tabs.windowCount(), 1);
        QCOMPARE(Open::keys(open.tabs.front()), QStringList({QStringLiteral("dashboard"), QStringLiteral("a"), QStringLiteral("b")}));
        QCOMPARE(open.tabs.front()->currentIndex(), 1);
    }

    void aTabMovesToAWindowOfItsOwnAndBack() {
        // Arrange
        FakeRunner runner;
        Open open(runner);
        open.tabs.restore();
        open.tabs.open(session(QStringLiteral("a")));
        WindowTabs* first = open.tabs.front();
        first->setSize({900, 600});
        const QPointer<SessionFollower> follower = open.tab(QStringLiteral("a"))->follower();

        // Act
        open.tabs.moveToNewWindow(open.tab(QStringLiteral("a")));
        const int apart = open.tabs.windowCount();
        const QSize size = open.tabs.front()->size();
        open.tabs.mergeAllWindows(first);

        // Assert
        QCOMPARE(apart, 2);
        QCOMPARE(size, QSize(900, 600));
        QTRY_COMPARE(open.tabs.windowCount(), 1);
        QCOMPARE(Open::keys(first), QStringList({QStringLiteral("dashboard"), QStringLiteral("a")}));
        QVERIFY(!follower.isNull());
    }

    void aTabDroppedOnNoWindowGetsItsOwnAndEscapeLeavesIt() {
        // Arrange
        FakeRunner runner;
        Open open(runner);
        open.tabs.restore();
        open.tabs.open(session(QStringLiteral("a")));

        // Act
        open.tabs.tabDragStarted(open.tab(QStringLiteral("a")));
        QTest::qWait(1);
        QKeyEvent escape(QEvent::KeyPress, Qt::Key_Escape, Qt::NoModifier);
        QCoreApplication::sendEvent(&open.closer, &escape);
        open.tabs.tabDragFinished(Qt::IgnoreAction);
        QTest::qWait(10);
        const int afterEscape = open.tabs.windowCount();
        open.tabs.tabDragStarted(open.tab(QStringLiteral("a")));
        open.tabs.tabDragFinished(Qt::IgnoreAction);

        // Assert
        QCOMPARE(afterEscape, 1);
        QTRY_COMPARE(open.tabs.windowCount(), 2);
    }

    void aTabIsDroppedWhereItLandsInEitherWindow() {
        // Arrange
        FakeRunner runner;
        Open open(runner);
        open.tabs.restore();
        for (const char* id : {"a", "b", "c"}) {
            open.tabs.open(session(QString::fromLatin1(id)));
        }
        WindowTabs* first = open.tabs.front();
        const auto drop = [&open](const QString& id, WindowTabs* window, int index) {
            open.tabs.tabDragStarted(open.tab(id));
            open.tabs.dropTab(session(id).key(), window, index);
            open.tabs.tabDragFinished(Qt::MoveAction);
            QTest::qWait(10);
        };

        // Act
        drop(QStringLiteral("a"), first, 4);
        const QStringList reordered = Open::keys(first);
        open.tabs.moveToNewWindow(open.tab(QStringLiteral("c")));
        WindowTabs* second = open.tabs.front();
        drop(QStringLiteral("b"), second, 0);

        // Assert
        QCOMPARE(reordered, QStringList({QStringLiteral("dashboard"), QStringLiteral("b"), QStringLiteral("c"), QStringLiteral("a")}));
        QCOMPARE(Open::keys(first), QStringList({QStringLiteral("dashboard"), QStringLiteral("a")}));
        QCOMPARE(Open::keys(second), QStringList({QStringLiteral("b"), QStringLiteral("c")}));
    }

    void aTabLastsUntilTheViewsInItsClosedWindowHaveGone() {
        // Arrange
        FakeRunner runner;
        Open open(runner);
        open.tabs.restore();
        open.tabs.open(session(QStringLiteral("a")));
        open.tabs.moveToNewWindow(open.tab(QStringLiteral("a")));
        WindowTabs* window = open.tabs.front();
        const QPointer<SessionTab> tab = open.tab(QStringLiteral("a"));
        int tabsLeftInWindow = -1;
        bool lastedAsLongAsItsViews = false;
        // As QML takes a window down: its view goes a step after it, and the views in that a step later.
        connect(&open.tabs, &QAbstractItemModel::rowsRemoved, this, [&] {
            tabsLeftInWindow = window->count();
            auto* view = new QObject(this);
            connect(view, &QObject::destroyed, this, [&] {
                auto* inner = new QObject(this);
                connect(inner, &QObject::destroyed, this, [&] { lastedAsLongAsItsViews = !tab.isNull(); });
                inner->deleteLater();
            });
            view->deleteLater();
        });

        // Act
        open.tabs.windowClosing(window);
        QTRY_VERIFY(tab.isNull());

        // Assert
        QCOMPARE(tabsLeftInWindow, 0);
        QVERIFY(lastedAsLongAsItsViews);
    }

    void theDashboardOpensAgainAsTheFirstTab() {
        // Arrange
        FakeRunner runner;
        Open open(runner);
        open.tabs.restore();
        open.tabs.open(session(QStringLiteral("a")));
        open.tabs.closeTab(open.tabs.tab(SessionTab::dashboardKey));
        QTRY_COMPARE(open.tabs.front()->count(), 1);

        // Act
        open.tabs.showDashboard();

        // Assert
        QCOMPARE(Open::keys(open.tabs.front()), QStringList({QStringLiteral("dashboard"), QStringLiteral("a")}));
        QVERIFY(open.tabs.front()->current()->isDashboard());
    }

    void windowsComeBackWithTheirTabsAndTheOneInFront() {
        // Arrange
        FakeRunner runner;
        FakeRunner later;
        Open open(runner);
        open.tabs.restore();
        for (const char* id : {"a", "b", "c"}) {
            open.tabs.open(session(QString::fromLatin1(id)));
        }
        WindowTabs* first = open.tabs.front();
        open.tabs.moveToNewWindow(open.tab(QStringLiteral("c")));
        open.tabs.front()->setSize({700, 500});
        open.tabs.front()->setSessionWidth(QStringLiteral("wide"));
        open.tabs.newSession({});
        open.tabs.windowActivated(first);
        first->select(1);

        // Act
        QTRY_VERIFY(QFile::exists(open.file()));
        QTest::qWait(600);
        SessionTabs restored(open.context(), open.file());
        restored.restore();

        // Assert: a session not started yet isn't kept.
        QCOMPARE(restored.windowCount(), 2);
        QCOMPARE(Open::keys(restored.front()), QStringList({QStringLiteral("dashboard"), QStringLiteral("a"), QStringLiteral("b")}));
        QCOMPARE(restored.front()->currentIndex(), 1);
        QCOMPARE(Open::keys(restored.windows().constFirst()), QStringList({QStringLiteral("c")}));
        QCOMPARE(restored.windows().constFirst()->size(), QSize(700, 500));
        QCOMPARE(restored.windows().constFirst()->sessionWidth(), QStringLiteral("wide"));
        QVERIFY(restored.front()->sessionWidth().isEmpty());
        QCOMPARE(QFile::permissions(open.file()) & ~(QFile::ReadUser | QFile::WriteUser), QFile::ReadOwner | QFile::WriteOwner);
    }

    void closingTheLastWindowKeepsItForNextTime() {
        // Arrange
        FakeRunner runner;
        Open open(runner);
        open.tabs.restore();
        open.tabs.open(session(QStringLiteral("a")));

        // Act
        open.tabs.windowClosing(open.tabs.front());
        QTRY_COMPARE(open.tabs.windowCount(), 0);
        QTest::qWait(600);

        // Assert
        const OpenWindows kept = OpenWindows::fromJson(JsonFile::read(open.file()).value_or(QJsonObject()));
        QCOMPARE(kept.windows.size(), 1);
        QCOMPARE(kept.windows.constFirst().tabs.size(), 2);
    }

    void oneBadEntryDoesntLoseTheRest() {
        // Arrange
        const OpenWindows::Tab shown{session(QStringLiteral("a"))};
        QJsonObject json =
            OpenWindows{.windows = {{.tabs = {{}, shown, {session(QStringLiteral("b"))}}, .selectedTab = 2}, {.tabs = {shown}}}}.toJson();
        QJsonArray windows = json.value(u"windows").toArray();
        QJsonObject first = windows.at(0).toObject();
        QJsonArray tabs = first.value(u"tabs").toArray();
        tabs.replace(0, QStringLiteral("not a tab"));
        first.insert(u"tabs", tabs);
        windows.replace(0, first);
        json.insert(u"windows", windows);

        // Act
        const OpenWindows read = OpenWindows::fromJson(json);

        // Assert: the second window's only tab is open in the first.
        QCOMPARE(read.windows.size(), 1);
        QCOMPARE(read.windows.constFirst().tabs.size(), 2);
        QCOMPARE(read.windows.constFirst().selectedTab, 1);
        QVERIFY(OpenWindows::fromJson({}).windows.isEmpty());
    }

    void aRestoredSessionThatsGoneClosesItsTab() {
        // Arrange
        FakeRunner runner;
        runner.answers.insert(QStringLiteral("session/open"), FakeRunner::error(1010, QStringLiteral("No such session.")));
        Open open(runner);
        JsonFile::write(open.file(), OpenWindows{.windows = {{.tabs = {{}, {session(QStringLiteral("gone"))}}}}}.toJson());
        open.tabs.restore();
        const int before = open.tabs.front()->count();

        // Act
        QVERIFY(open.connect());

        // Assert
        QCOMPARE(before, 2);
        QTRY_COMPARE(Open::keys(open.tabs.front()), QStringList({QStringLiteral("dashboard")}));
    }

    void aReconnectAsksOnlyForWhatWasMissed() {
        // Arrange
        FakeRunner runner;
        runner.answers.insert(QStringLiteral("session/open"), FakeRunner::result({{QStringLiteral("replay"), QStringLiteral("full")}}));
        Open open(runner);
        QVERIFY(open.connect());
        open.tabs.open(session(QStringLiteral("a")));
        QTRY_COMPARE(runner.paramsOf(QStringLiteral("session/open")).size(), 1);
        runner.notify(sessionEvent, chunk(QStringLiteral("a"), QStringLiteral("s:1"), QStringLiteral("user_message_chunk"),
                                          QStringLiteral("m_1"), QStringLiteral("Hello")));
        runner.notify(caughtUp, {{QStringLiteral("sessionId"), QStringLiteral("claude:a")}});
        SessionFollower* follower = open.tab(QStringLiteral("a"))->follower();
        QTRY_VERIFY(follower->isLoaded());
        runner.answers.insert(QStringLiteral("session/open"), FakeRunner::result({{QStringLiteral("replay"), QStringLiteral("resumed")}}));

        // Act
        open.runners.local()->reconnect();
        QTRY_COMPARE(runner.paramsOf(QStringLiteral("session/open")).size(), 2);

        // Assert
        QCOMPARE(runner.paramsOf(QStringLiteral("session/open")).constLast().value(u"after").toString(), QStringLiteral("s:1"));
        QTest::qWait(10);
        QCOMPARE(positions(follower), QStringList({QStringLiteral("s:1")}));
    }

    void onlyATabSomeoneLooksAtReadsItsSession() {
        // Arrange
        FakeRunner runner;
        Open open(runner);
        QVERIFY(open.connect());

        // Act
        open.tabs.open(session(QStringLiteral("a")));
        QTRY_COMPARE(runner.paramsOf(QStringLiteral("session/open")).size(), 1);
        QTest::qWait(10);
        open.tab(QStringLiteral("a"))->setSeen(true);
        QTRY_COMPARE(runner.paramsOf(QStringLiteral("session/setReading")).size(), 1);
        open.tabs.restore();
        open.tabs.closeTab(open.tab(QStringLiteral("a")));
        QTRY_COMPARE(runner.paramsOf(QStringLiteral("session/unfollow")).size(), 1);

        // Assert
        const QJsonObject opened = runner.paramsOf(QStringLiteral("session/open")).constFirst();
        QVERIFY(opened.value(u"readOnly").toBool());
        QCOMPARE(opened.value(u"reading"), QJsonValue(false));
        QCOMPARE(runner.paramsOf(QStringLiteral("session/setReading")).constFirst().value(u"reading"), QJsonValue(true));
    }

    void aDraftBecomesItsSessionInPlace() {
        // Arrange
        FakeRunner runner;
        runner.answers.insert(QStringLiteral("session/new"),
                              FakeRunner::result({{QStringLiteral("replay"), QStringLiteral("full")},
                                                  {QStringLiteral("session"), FakeRunner::session(QStringLiteral("new"))}}));
        runner.answers.insert(QStringLiteral("session/prompt"), FakeRunner::error(1020, QStringLiteral("The agent is restarting.")));
        Open open(runner);
        QVERIFY(open.connect());
        open.tabs.restore();
        open.tabs.newSession({.runnerId = {}, .folder = QStringLiteral("/home/someone/notes"), .lineId = {}, .options = {}});
        SessionTab* tab = open.tabs.front()->current();
        Composer* composer = tab->composer();
        const bool couldSend = composer->canSend();
        composer->prompt()->insert(0, 0, QStringLiteral("Write a README"));

        // Act
        composer->send();
        QTRY_COMPARE(composer->failure(), QStringLiteral("The agent is restarting."));
        const QString kept = composer->prompt()->text();
        runner.answers.remove(QStringLiteral("session/prompt"));
        composer->send();
        QTRY_VERIFY(tab->follower() != nullptr);

        // Assert: trying again sends the same prompt to the same session, which is never opened twice.
        QVERIFY(!couldSend);
        QCOMPARE(kept, QStringLiteral("Write a README"));
        QCOMPARE(tab->key(), session(QStringLiteral("new")).key());
        QCOMPARE(tab->composer(), composer);
        QVERIFY(composer->isEmpty());
        QCOMPARE(open.tabs.front()->currentIndex(), 1);
        const QJsonObject started{{QStringLiteral("lineId"), QStringLiteral("claude")},
                                  {QStringLiteral("cwd"), QStringLiteral("/home/someone/notes")}};
        QCOMPARE(runner.paramsOf(QStringLiteral("session/new")), QList<QJsonObject>({started}));
        QVERIFY(runner.paramsOf(QStringLiteral("session/open")).isEmpty());
        const QList<QJsonObject> prompts = runner.paramsOf(QStringLiteral("session/prompt"));
        QCOMPARE(prompts.size(), 2);
        QCOMPARE(prompts.constFirst(), prompts.constLast());
        QVERIFY(!prompts.constFirst().value(u"idempotencyKey").toString().isEmpty());
    }

    void aLinkOpensItsSessionOnlyOnARunnerThisDeviceKnows() {
        // Arrange
        FakeRunner runner;
        const QByteArray pin(32, 'k');
        runner.answers.insert(QStringLiteral("hello"),
                              FakeRunner::result({{QStringLiteral("protocolVersion"), 1},
                                                  {QStringLiteral("signedIn"), true},
                                                  {QStringLiteral("runner"),
                                                   QJsonObject{{QStringLiteral("name"), QStringLiteral("Clu")},
                                                               {QStringLiteral("keyHash"), QString::fromLatin1(pin.toBase64())}}}}));
        Open open(runner);
        QVERIFY(open.connect());
        open.tabs.restore();
        open.tabs.open(session(QStringLiteral("a")));
        TranscriptBridge* transcript = open.tab(QStringLiteral("a"))->transcript();
        QSignalSpy refused(&open.tabs, &SessionTabs::linkRefused);
        const auto click = [transcript](const QByteArray& key) {
            const QJsonObject message{{QStringLiteral("type"), QStringLiteral("openLink")},
                                      {QStringLiteral("url"), SessionLink::text(key, QStringLiteral("claude:b"))}};
            transcript->receive(QString::fromUtf8(QJsonDocument(message).toJson()));
        };

        // Act
        click(QByteArray(32, 'x'));
        const qsizetype afterUnknown = open.tabs.tabs().size();
        click(pin);

        // Assert
        QCOMPARE(refused.size(), 1);
        QCOMPARE(afterUnknown, 2);
        QVERIFY(open.tab(QStringLiteral("b")) != nullptr);
        QVERIFY(runner.paramsOf(QStringLiteral("session/prompt")).isEmpty());
    }

    void thePaletteGoesToTabsSessionsAndCommands() {
        // Arrange
        FakeRunner runner;
        runner.lists({FakeRunner::session(QStringLiteral("notes")), FakeRunner::session(QStringLiteral("garden")),
                      FakeRunner::session(QStringLiteral("hidden"), {{QStringLiteral("archived"), true}})});
        Open open(runner);
        QVERIFY(open.connect());
        open.tabs.restore();
        open.tabs.open(session(QStringLiteral("notes")));
        CommandPalette palette(open.runners, open.tabs, open.folder.filePath(QStringLiteral("palette.json")));
        const QVariantList commands{QVariantMap{{QStringLiteral("id"), QStringLiteral("View 0")},
                                                {QStringLiteral("title"), QStringLiteral("Show Sidebar")},
                                                {QStringLiteral("menu"), QStringLiteral("View")}}};
        const auto titles = [&palette] {
            QStringList titles;
            for (int row = 0; row < palette.rowCount(); ++row) {
                titles.append(palette.data(palette.index(row), CommandPalette::TitleRole).toString());
            }
            return titles;
        };

        // Act
        palette.begin(commands);
        const QStringList before = titles();
        palette.setQuery(QStringLiteral("hidden"));
        const QStringList archived = titles();
        palette.setQuery(QStringLiteral("sidebar"));
        const int command = palette.choose();
        palette.begin(commands);
        palette.setQuery(QStringLiteral("garden"));
        const int opened = palette.choose();

        // Assert
        QCOMPARE(before, QStringList({QStringLiteral("Dashboard"), QStringLiteral("notes"), QStringLiteral("Show Sidebar")}));
        QVERIFY(archived.isEmpty());
        QCOMPARE(command, 0);
        QCOMPARE(opened, -1);
        QCOMPARE(open.tabs.front()->current()->key(), session(QStringLiteral("garden")).key());
    }

    void browsingListsTheTypedFolderAndChoosesOnlyWhatTheRunnerCanRead() {
        // Arrange
        FakeRunner runner;
        runner.answering = [](const QJsonObject& request) -> std::optional<QJsonObject> {
            if (request.value(u"method").toString() != u"files/browse") {
                return std::nullopt;
            }
            const QString path = request.value(u"params").toObject().value(u"path").toString(QStringLiteral("/home/someone"));
            if (path == u"/home/someone/missing") {
                return FakeRunner::error(-32602, QStringLiteral("No such folder."));
            }
            return FakeRunner::result(
                {{QStringLiteral("path"), path},
                 {QStringLiteral("folders"), QJsonArray{QJsonObject{{QStringLiteral("name"), QStringLiteral("work")}},
                                                        QJsonObject{{QStringLiteral("name"), QStringLiteral("Notes")}}}}});
        };
        Open open(runner);
        QVERIFY(open.connect());
        FolderBrowser browser;
        browser.setLink(open.runners.local());
        QSignalSpy chosen(&browser, &FolderBrowser::chosen);

        // Act
        browser.start({});
        QTRY_COMPARE(browser.names(), QStringList({QStringLiteral("Notes"), QStringLiteral("work")}));
        const QString home = browser.path();
        browser.setPath(QStringLiteral("~/missing"));
        browser.choose();
        QTRY_COMPARE(browser.choosingFailure(), QStringLiteral("No such folder."));
        const qsizetype afterRefusal = chosen.size();
        browser.setPath(QStringLiteral("~/Notes/"));
        browser.choose();

        // Assert
        QTRY_COMPARE(chosen.size(), 1);
        QCOMPARE(home, QStringLiteral("/home/someone/"));
        QCOMPARE(afterRefusal, 0);
        QCOMPARE(chosen.constFirst().constFirst().toString(), QStringLiteral("/home/someone/Notes"));
    }

    void aTypedPathIsItsFolderAndTheStartOfAName() {
        // Arrange
        const QStringList names{QStringLiteral(".config"), QStringLiteral("old-notes"), QStringLiteral("Notes"), QStringLiteral("work")};
        const QString home = QStringLiteral("/home/someone");

        // Act
        const TypedPath typed = TypedPath::read(QStringLiteral("~/projects/no"));
        const TypedPath folder = TypedPath::read(QStringLiteral("~/projects/"));

        // Assert
        QCOMPARE(typed.folder, QStringLiteral("~/projects/"));
        QCOMPARE(typed.suggestions(names), QStringList({QStringLiteral("Notes"), QStringLiteral("old-notes")}));
        QCOMPARE(folder.suggestions(names).size(), 3);
        QCOMPARE(TypedPath::read(QStringLiteral("~/.")).suggestions(names), QStringList({QStringLiteral(".config")}));
        QCOMPARE(folder.parentFolder(home), QStringLiteral("/home/someone/"));
        QVERIFY(typed.parentFolder(home).isEmpty());
        QVERIFY(TypedPath::read(QStringLiteral("/")).parentFolder(home).isEmpty());
        QCOMPARE(TypedPath::expanded(QStringLiteral("~/a"), home), QStringLiteral("/home/someone/a"));
    }
};

QTEST_MAIN(SessionTabsTests)
#include "SessionTabsTests.moc"
