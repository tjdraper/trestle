#include "../Runners/EmptyKeyring.h"
#include "../Runners/FakeRunner.h"
#include "Dashboard/SessionCommands.h"
#include "Dashboard/SessionRow.h"

#include <QAbstractItemModelTester>
#include <QSignalSpy>
#include <QTemporaryDir>
#include <QtTest>

namespace {

QString daysAgo(int days) {
    return QDateTime::currentDateTimeUtc().addDays(-days).toString(Qt::ISODate);
}

// A dashboard over one runner in memory, connected.
struct Shown {
    explicit Shown(FakeRunner& runner)
        : settings(folder.filePath(QStringLiteral("settings.conf")), QSettings::IniFormat), runners(keyring, runner.link(true)),
          model(runners, settings), commands(model, [this](const QString& text) { copied = text; }) {}

    [[nodiscard]] bool connect() {
        runners.start();
        return QTest::qWaitFor([this] { return runners.local()->isConnected(); }) && settle();
    }
    // Once the dashboard has listed what changed.
    [[nodiscard]] bool settle() {
        QSignalSpy listed(&model, &DashboardModel::listed);
        model.refresh();
        return !listed.isEmpty();
    }
    [[nodiscard]] QStringList titles() {
        QStringList titles;
        for (const KeyedRows::Row& row : model.sessions()->rows()) {
            titles.append(row.value.value<SessionRow>().title);
        }
        return titles;
    }
    [[nodiscard]] QStringList sections() {
        QStringList sections;
        for (const KeyedRows::Row& row : model.sessions()->rows()) {
            sections.append(row.section);
        }
        return sections;
    }
    [[nodiscard]] static QString key(const QString& id) { return QStringLiteral("fake|claude:") + id; }

    QTemporaryDir folder;
    QSettings settings;
    EmptyKeyring keyring{};
    RunnersStore runners;
    DashboardModel model;
    QString copied;
    SessionCommands commands;
};

KeyedRows::Row row(const QString& key, int value = 0) {
    return {.key = key, .section = {}, .value = value};
}

SearchHit hit(const QString& id) {
    SearchHit hit;
    hit.session.sessionId = id;
    return hit;
}

} // namespace

class DashboardTests : public QObject {
    Q_OBJECT

private slots:
    void whatNeedsYouComesFirstThenPinsThenDays() {
        // Arrange
        FakeRunner runner;
        runner.lists({FakeRunner::session(QStringLiteral("today")),
                      FakeRunner::session(QStringLiteral("old"), {{QStringLiteral("updatedAt"), daysAgo(1)}}),
                      FakeRunner::session(QStringLiteral("pinned"), {{QStringLiteral("pinned"), true}}),
                      FakeRunner::session(QStringLiteral("unread"), {{QStringLiteral("unread"), true}}),
                      FakeRunner::session(QStringLiteral("archived"), {{QStringLiteral("archived"), true}})});
        Shown shown(runner);

        // Act
        QVERIFY(shown.connect());

        // Assert
        QCOMPARE(shown.titles(),
                 QStringList({QStringLiteral("unread"), QStringLiteral("pinned"), QStringLiteral("today"), QStringLiteral("old")}));
        QCOMPARE(shown.sections(), QStringList({QStringLiteral("Needs You"), QStringLiteral("Pinned"), QStringLiteral("Today"),
                                                QStringLiteral("Yesterday")}));
    }

    void everyPageOfTheListIsReadAndAChangeBetweenPagesIsKept() {
        // Arrange
        FakeRunner runner;
        runner.answers.insert(QStringLiteral("projects/list"),
                              FakeRunner::result({{QStringLiteral("projects"), QJsonArray{FakeRunner::project(QStringLiteral("p_1"))}}}));
        runner.answering = [&runner](const QJsonObject& request) -> std::optional<QJsonObject> {
            if (request.value(u"method").toString() != u"sessions/list") {
                return std::nullopt;
            }
            if (request.value(u"params").toObject().contains(u"cursor")) {
                return FakeRunner::result({{QStringLiteral("sessions"), QJsonArray{FakeRunner::session(QStringLiteral("second"))}}});
            }
            QTimer::singleShot(0, [&runner] {
                runner.notify(QStringLiteral("sessions/changed"),
                              {{QStringLiteral("changed"), QJsonArray{FakeRunner::session(QStringLiteral("between"))}}});
            });
            return FakeRunner::result({{QStringLiteral("sessions"), QJsonArray{FakeRunner::session(QStringLiteral("first"))}},
                                       {QStringLiteral("nextCursor"), QStringLiteral("c_1")}});
        };
        Shown shown(runner);

        // Act
        QVERIFY(shown.connect());

        // Assert
        QTRY_COMPARE(shown.runners.local()->sessions().byId().size(), 3);
        const QList<QJsonObject> asked = runner.paramsOf(QStringLiteral("sessions/list"));
        QCOMPARE(asked.size(), 2);
        QVERIFY(asked.constFirst().value(u"subscribe").toBool());
        QCOMPARE(asked.constLast().value(u"cursor").toString(), QStringLiteral("c_1"));
    }

    void aChangeMovesASessionAndARemovalTakesItAway() {
        // Arrange
        FakeRunner runner;
        runner.lists({FakeRunner::session(QStringLiteral("one")), FakeRunner::session(QStringLiteral("two"))});
        Shown shown(runner);
        QVERIFY(shown.connect());

        // Act
        runner.notify(
            QStringLiteral("sessions/changed"),
            {{QStringLiteral("changed"),
              QJsonArray{FakeRunner::session(QStringLiteral("two"), {{QStringLiteral("state"), QStringLiteral("waitingOnPerson")}})}},
             {QStringLiteral("removed"), QJsonArray{QStringLiteral("claude:one")}}});

        // Assert
        QTRY_COMPARE(shown.titles(), QStringList({QStringLiteral("two")}));
        QCOMPARE(shown.sections(), QStringList({QStringLiteral("Needs You")}));
    }

    void thePlaceAndTheFiltersNarrowTheList() {
        // Arrange
        FakeRunner runner;
        runner.lists({FakeRunner::session(QStringLiteral("notes")),
                      FakeRunner::session(QStringLiteral("working"), {{QStringLiteral("projectId"), QStringLiteral("p_2")},
                                                                      {QStringLiteral("state"), QStringLiteral("running")}}),
                      FakeRunner::session(QStringLiteral("lastMonth"), {{QStringLiteral("projectId"), QStringLiteral("p_2")},
                                                                        {QStringLiteral("updatedAt"), daysAgo(20)}})},
                     {FakeRunner::project(QStringLiteral("p_1")), FakeRunner::project(QStringLiteral("p_2"))});
        Shown shown(runner);
        QVERIFY(shown.connect());

        // Act
        shown.model.sidebar()->setPlace(
            {.kind = SidebarPlace::Kind::Project, .runnerId = QStringLiteral("fake"), .projectId = QStringLiteral("p_2")});
        const QStringList inProject = shown.titles();
        shown.model.filters()->setDays(DashboardFilters::Days::LastWeek);
        const QStringList inWeek = shown.titles();
        shown.model.filters()->setStatus(DashboardFilters::Status::Unread);
        const QStringList unread = shown.titles();

        // Assert
        QCOMPARE(inProject, QStringList({QStringLiteral("working"), QStringLiteral("lastMonth")}));
        QCOMPARE(inWeek, QStringList({QStringLiteral("working")}));
        QVERIFY(unread.isEmpty());
        QCOMPARE(shown.model.emptyTitle(), QStringLiteral("No Matching Sessions"));
    }

    void archivedSessionsShowOnlyInTheArchive() {
        // Arrange
        FakeRunner runner;
        runner.lists({FakeRunner::session(QStringLiteral("kept")),
                      FakeRunner::session(QStringLiteral("away"), {{QStringLiteral("archived"), true}, {QStringLiteral("unread"), true}})});
        Shown shown(runner);
        QVERIFY(shown.connect());

        // Act
        const QStringList all = shown.titles();
        shown.model.sidebar()->setPlace({.kind = SidebarPlace::Kind::NeedsYou});
        const QStringList needsYou = shown.titles();
        shown.model.sidebar()->setPlace({.kind = SidebarPlace::Kind::Archived});

        // Assert
        QCOMPARE(all, QStringList({QStringLiteral("kept")}));
        QVERIFY(needsYou.isEmpty());
        QCOMPARE(shown.titles(), QStringList({QStringLiteral("away")}));
    }

    void searchAsksTheRunnerWithThePlacesFiltersAndOpensAtTheMatch() {
        // Arrange
        FakeRunner runner;
        runner.lists({FakeRunner::session(QStringLiteral("notes"))});
        const QJsonObject found{{QStringLiteral("session"), FakeRunner::session(QStringLiteral("notes"))},
                                {QStringLiteral("messageId"), QStringLiteral("m_7")},
                                {QStringLiteral("snippet"), QJsonArray{QJsonObject{{QStringLiteral("text"), QStringLiteral("read ")}},
                                                                       QJsonObject{{QStringLiteral("text"), QStringLiteral("<img>")},
                                                                                   {QStringLiteral("match"), true}}}}};
        runner.answers.insert(QStringLiteral("sessions/search"), FakeRunner::result({{QStringLiteral("hits"), QJsonArray{found}}}));
        Shown shown(runner);
        QVERIFY(shown.connect());
        shown.model.sidebar()->setPlace(
            {.kind = SidebarPlace::Kind::Project, .runnerId = QStringLiteral("fake"), .projectId = QStringLiteral("p_1")});
        QSignalSpy opened(&shown.commands, &SessionCommands::openRequested);

        // Act
        shown.model.setQuery(QStringLiteral("read"));
        QTRY_COMPARE(shown.titles(), QStringList({QStringLiteral("notes")}));
        shown.model.click(Shown::key(QStringLiteral("notes")), false, false);
        shown.commands.open();

        // Assert
        const QJsonObject asked = runner.paramsOf(QStringLiteral("sessions/search")).constLast();
        QCOMPARE(asked.value(u"query").toString(), QStringLiteral("read"));
        QCOMPARE(asked.value(u"projectId").toString(), QStringLiteral("p_1"));
        QCOMPARE(shown.sections(), QStringList({QStringLiteral("1 session")}));
        // A session's words never become markup.
        QCOMPARE(shown.model.sessions()->rows().constFirst().value.value<SessionRow>().snippet, QStringLiteral("read <b>&lt;img&gt;</b>"));
        QCOMPARE(opened.size(), 1);
        QCOMPARE(opened.constFirst().constFirst().value<SessionReference>().messageId, QStringLiteral("m_7"));
    }

    void aRunnerThatFailsASearchIsNamed() {
        // Arrange
        FakeRunner runner;
        runner.lists({});
        runner.answers.insert(QStringLiteral("sessions/search"), FakeRunner::error(-32603, QStringLiteral("No")));
        Shown shown(runner);
        QVERIFY(shown.connect());

        // Act
        shown.model.setQuery(QStringLiteral("read"));

        // Assert
        QTRY_COMPARE(shown.model.emptyTitle(), QStringLiteral("Clu didn’t answer."));
    }

    void resultsTakeEachRunnersBestInTurn() {
        // Arrange
        FakeRunner first;
        FakeRunner second;
        const RunnerLink::Ptr ivy = first.link(false);
        const RunnerLink::Ptr clu = second.link(false);

        // Act
        const QList<DashboardSearch::Result> merged = DashboardSearch::merge(
            {{.link = ivy, .hits = {hit(QStringLiteral("i1")), hit(QStringLiteral("i2")), hit(QStringLiteral("i3"))}},
             {.link = clu, .hits = {hit(QStringLiteral("c1"))}}});

        // Assert
        QStringList ids;
        for (const DashboardSearch::Result& result : merged) {
            ids.append(result.hit.session.sessionId);
        }
        QCOMPARE(ids, QStringList({QStringLiteral("i1"), QStringLiteral("c1"), QStringLiteral("i2"), QStringLiteral("i3")}));
    }

    void theSelectionsCommandsGoToTheRunner() {
        // Arrange
        FakeRunner runner;
        runner.lists({FakeRunner::session(QStringLiteral("one"), {{QStringLiteral("pinned"), true}}),
                      FakeRunner::session(QStringLiteral("two"), {{QStringLiteral("unread"), true}})});
        Shown shown(runner);
        QVERIFY(shown.connect());
        shown.model.selectAll();

        // Act
        const bool pins = shown.commands.pins();
        shown.commands.pin();
        shown.commands.copyResume();
        shown.model.click(Shown::key(QStringLiteral("two")), false, false);
        shown.commands.markRead();
        shown.commands.archive();
        QTRY_COMPARE(runner.paramsOf(QStringLiteral("session/organize")).size(), 4);

        // Assert
        const QList<QJsonObject> asked = runner.paramsOf(QStringLiteral("session/organize"));
        QVERIFY(pins);
        QCOMPARE(std::ranges::count_if(asked, [](const QJsonObject& params) { return params.value(u"pinned").toBool(); }), 2);
        const QJsonObject reading{{QStringLiteral("sessionId"), QStringLiteral("claude:two")}, {QStringLiteral("read"), true}};
        const QJsonObject archiving{{QStringLiteral("sessionId"), QStringLiteral("claude:two")}, {QStringLiteral("archived"), true}};
        QVERIFY(asked.contains(reading));
        QVERIFY(asked.contains(archiving));
        QVERIFY(shown.copied.contains(QStringLiteral("cd '/home/someone/notes' && claude --resume two")));
        QCOMPARE(shown.copied.count(u'\n'), 1);
    }

    void deletingWaitsForAPersonAndTakesWhatTheyWereAskedAbout() {
        // Arrange
        FakeRunner runner;
        runner.lists({FakeRunner::session(QStringLiteral("one")), FakeRunner::session(QStringLiteral("two"))});
        Shown shown(runner);
        QVERIFY(shown.connect());
        shown.model.click(Shown::key(QStringLiteral("one")), false, false);
        QSignalSpy asked(&shown.commands, &SessionCommands::deletionAsked);

        // Act
        shown.commands.askToDelete();
        QTest::qWait(20);
        const qsizetype before = runner.paramsOf(QStringLiteral("session/delete")).size();
        shown.model.click(Shown::key(QStringLiteral("two")), false, false);
        shown.commands.confirmDeletion();
        QTRY_COMPARE(runner.paramsOf(QStringLiteral("session/delete")).size(), 1);

        // Assert
        QCOMPARE(before, 0);
        QCOMPARE(asked.constFirst().constFirst().toString(), QStringLiteral("Delete “one”?"));
        QCOMPARE(runner.paramsOf(QStringLiteral("session/delete")).constFirst().value(u"sessionId").toString(),
                 QStringLiteral("claude:one"));
    }

    void anImportedSessionSaysWhereItsFromAndKeepsItsTitle() {
        // Arrange
        FakeRunner runner;
        const QJsonObject imported{{QStringLiteral("lineId"), QStringLiteral("imported-amp")},
                                   {QStringLiteral("importedFrom"), QStringLiteral("Amp")}};
        runner.lists({FakeRunner::session(QStringLiteral("one"), imported), FakeRunner::session(QStringLiteral("two"))});
        Shown shown(runner);
        QVERIFY(shown.connect());
        QSignalSpy asked(&shown.commands, &SessionCommands::deletionAsked);

        // Act
        shown.model.click(Shown::key(QStringLiteral("two")), false, false);
        const bool renamesALinesSession = shown.commands.canRename();
        shown.commands.askToDelete();
        shown.model.click(Shown::key(QStringLiteral("one")), false, false);
        const bool renamesAnImportedOne = shown.commands.canRename();
        shown.commands.askToDelete();
        const QString location = shown.model.selectedItems().constFirst().location();

        // Assert
        QVERIFY(renamesALinesSession);
        QVERIFY(!renamesAnImportedOne);
        QVERIFY(location.endsWith(QStringLiteral("Imported from Amp")));
        QVERIFY(asked.at(0).at(1).toString().contains(QStringLiteral("in its harness too")));
        QVERIFY(asked.at(1).at(1).toString().contains(QStringLiteral("nothing where it came from")));
        const QVariantMap source{{QStringLiteral("lineId"), QStringLiteral("imported-amp")},
                                 {QStringLiteral("name"), QStringLiteral("Amp (Imported)")}};
        QCOMPARE(shown.model.importedSources(), QVariantList{source});
    }

    void renamingSetsTheHarnesssTitleOnlyWhenItChanged() {
        // Arrange
        FakeRunner runner;
        runner.lists({FakeRunner::session(QStringLiteral("one"))});
        Shown shown(runner);
        QVERIFY(shown.connect());
        shown.model.click(Shown::key(QStringLiteral("one")), false, false);

        // Act
        shown.commands.rename();
        const QString renaming = shown.model.renamingKey();
        shown.commands.endRenaming(QStringLiteral(" one "));
        shown.commands.rename();
        shown.commands.endRenaming(QStringLiteral("Better"));
        QTRY_COMPARE(runner.paramsOf(QStringLiteral("session/setTitle")).size(), 1);

        // Assert
        QCOMPARE(renaming, Shown::key(QStringLiteral("one")));
        QVERIFY(shown.model.renamingKey().isEmpty());
        QCOMPARE(runner.paramsOf(QStringLiteral("session/setTitle")).constFirst().value(u"title").toString(), QStringLiteral("Better"));
    }

    void aRefusalIsToldToThePerson() {
        // Arrange
        FakeRunner runner;
        runner.lists({FakeRunner::session(QStringLiteral("one"))});
        runner.answers.insert(QStringLiteral("session/organize"), FakeRunner::error(1012, QStringLiteral("A terminal has it open.")));
        Shown shown(runner);
        QVERIFY(shown.connect());
        shown.model.selectAll();
        QSignalSpy failed(&shown.commands, &SessionCommands::failed);

        // Act
        shown.commands.pin();

        // Assert
        QTRY_COMPARE(failed.size(), 1);
        QCOMPARE(failed.constFirst().constFirst().toString(), QStringLiteral("A terminal has it open."));
    }

    void draggingAFavoriteReordersItAtOnceAndTellsTheRunner() {
        // Arrange
        FakeRunner runner;
        runner.lists({}, {FakeRunner::project(QStringLiteral("a"), true), FakeRunner::project(QStringLiteral("b"), true),
                          FakeRunner::project(QStringLiteral("c"), true), FakeRunner::project(QStringLiteral("d"))});
        Shown shown(runner);
        QVERIFY(shown.connect());
        const auto keyOf = [](const QString& project) {
            return SidebarPlace{.kind = SidebarPlace::Kind::Favorite, .runnerId = QStringLiteral("fake"), .projectId = project}.key();
        };
        const KeyedRows& rows = *shown.model.sidebar()->rows();

        // Act
        shown.commands.moveFavorite(keyOf(QStringLiteral("c")), rows.indexOf(keyOf(QStringLiteral("a"))));
        shown.commands.moveFavorite(keyOf(QStringLiteral("a")), 0);
        QTRY_COMPARE(runner.paramsOf(QStringLiteral("projects/orderFavorites")).size(), 1);

        // Assert
        const QJsonArray order{QStringLiteral("c"), QStringLiteral("a"), QStringLiteral("b")};
        QCOMPARE(runner.paramsOf(QStringLiteral("projects/orderFavorites")).constFirst().value(u"projectIds").toArray(), order);
        QCOMPARE(shown.runners.local()->sessions().favorites().constFirst().projectId, QStringLiteral("c"));
    }

    void theSidebarSkipsHeadingsAndHidesProjectsWithNothingLeft() {
        // Arrange
        FakeRunner runner;
        runner.lists({FakeRunner::session(QStringLiteral("one"))},
                     {FakeRunner::project(QStringLiteral("p_1")), FakeRunner::project(QStringLiteral("empty"))});
        Shown shown(runner);
        QVERIFY(shown.connect());
        DashboardSidebar& sidebar = *shown.model.sidebar();

        // Act: Needs You, Pinned, Archived, then past the Runners heading.
        for (int step = 0; step < 4; ++step) {
            sidebar.move(1);
        }
        const SidebarPlace::Kind runnerPlace = sidebar.place().kind;
        sidebar.move(1);
        const SidebarPlace project = sidebar.place();
        sidebar.move(1);

        // Assert
        QCOMPARE(runnerPlace, SidebarPlace::Kind::Runner);
        QCOMPARE(project.projectId, QStringLiteral("p_1"));
        QCOMPARE(sidebar.place(), project);
    }

    void aSelectionExtendsTogglesAndForgetsWhatLeft() {
        // Arrange
        const QStringList rows{QStringLiteral("a"), QStringLiteral("b"), QStringLiteral("c"), QStringLiteral("d")};
        DashboardSelection selection;

        // Act, Assert
        selection.click(rows, QStringLiteral("b"), false, false);
        selection.click(rows, QStringLiteral("d"), true, false);
        QCOMPARE(selection.keys(), QStringList({QStringLiteral("b"), QStringLiteral("c"), QStringLiteral("d")}));
        selection.move(rows, -3, true);
        QCOMPARE(selection.keys(), QStringList({QStringLiteral("a"), QStringLiteral("b")}));
        selection.click(rows, QStringLiteral("d"), false, true);
        QCOMPARE(selection.keys(), QStringList({QStringLiteral("a"), QStringLiteral("b"), QStringLiteral("d")}));
        selection.keepOnly({QStringLiteral("a"), QStringLiteral("c")});
        QCOMPARE(selection.keys(), QStringList({QStringLiteral("a")}));
        QVERIFY(selection.cursor().isEmpty());
    }

    void rowsMoveInPlaceWithoutStartingOver() {
        // Arrange
        KeyedRows rows;
        const QAbstractItemModelTester tester(&rows);
        rows.replace({row(QStringLiteral("a")), row(QStringLiteral("b")), row(QStringLiteral("c")), row(QStringLiteral("d"))});
        QSignalSpy reset(&rows, &QAbstractItemModel::modelReset);
        QSignalSpy changed(&rows, &QAbstractItemModel::dataChanged);

        // Act
        rows.update({row(QStringLiteral("d")), row(QStringLiteral("a"), 1), row(QStringLiteral("e")), row(QStringLiteral("c"))});

        // Assert
        QCOMPARE(rows.keys(), QStringList({QStringLiteral("d"), QStringLiteral("a"), QStringLiteral("e"), QStringLiteral("c")}));
        QCOMPARE(rows.rows().at(1).value.toInt(), 1);
        QCOMPARE(changed.size(), 1);
        QVERIFY(reset.isEmpty());
    }

    void aDayIsNamedByHowLongAgoItWas() {
        // Arrange
        const QDate today(2026, 12, 19);
        const auto heading = [today](QDate day) { return DayRange::heading(day.startOfDay().addSecs(3600), today); };

        // Act, Assert
        QCOMPARE(heading(today), QStringLiteral("Today"));
        QCOMPARE(heading(today.addDays(-1)), QStringLiteral("Yesterday"));
        QCOMPARE(heading(today.addDays(-6)), QLocale().dayName(today.addDays(-6).dayOfWeek()));
        QCOMPARE(heading(today.addDays(-7)), QLocale().toString(today.addDays(-7), QStringLiteral("MMMM d")));
        QCOMPARE(heading(today.addYears(-1)), QLocale().toString(today.addYears(-1), QStringLiteral("MMMM d, yyyy")));
        QCOMPARE(DayRange::heading({}, today), QStringLiteral("Earlier"));
    }

    void aRangeHoldsItsLastDayWhole() {
        // Arrange
        const QDate today(2026, 12, 19);
        const DayRange range{.kind = DayRange::Kind::Days, .from = QDate(2026, 12, 1), .through = QDate(2026, 12, 3)};

        // Act
        const std::optional<DayRange::Interval> interval = range.interval(today);

        // Assert
        QVERIFY(interval.has_value());
        QVERIFY(interval->contains(QDate(2026, 12, 3).endOfDay()));
        QVERIFY(!interval->contains(QDate(2026, 12, 4).startOfDay()));
        QVERIFY(!DayRange{}.interval(today));
    }

    void aProblemNamesItselfAndACancelledTurnIsntOne() {
        // Arrange
        const auto titleOf = [](const QJsonObject& fields) {
            const std::optional<SessionSummary> summary = SessionSummary::read(FakeRunner::session(QStringLiteral("one"), fields));
            return summary ? SessionStatus(*summary).title() : QStringLiteral("unread");
        };
        const auto error = [](int code) { return QJsonObject{{QStringLiteral("error"), QJsonObject{{QStringLiteral("code"), code}}}}; };

        // Act, Assert
        QCOMPARE(titleOf(error(1023)), QStringLiteral("Needs Login"));
        QCOMPARE(titleOf(error(1040)), QStringLiteral("Failed"));
        QCOMPARE(titleOf({{QStringLiteral("stopReason"), QStringLiteral("max_tokens")}}), QStringLiteral("Token Limit"));
        QCOMPARE(titleOf({{QStringLiteral("stopReason"), QStringLiteral("cancelled")}}), QString());
        QCOMPARE(titleOf({{QStringLiteral("state"), QStringLiteral("heldByTerminal")}, {QStringLiteral("unread"), true}}),
                 QStringLiteral("In Terminal"));
    }
};

QTEST_GUILESS_MAIN(DashboardTests)
#include "DashboardTests.moc"
