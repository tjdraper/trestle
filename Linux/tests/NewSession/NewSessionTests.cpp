#include "../Runners/EmptyKeyring.h"
#include "../Runners/FakeRunner.h"
#include "NewSession/ChoiceList.h"
#include "NewSession/SessionDraft.h"
#include "Session/SessionSettings.h"
#include "Tabs/SessionTab.h"

#include <QSettings>
#include <QTemporaryDir>
#include <QtTest>

#include <memory>

namespace {

const QString claude = QStringLiteral("claude");
const QString setOption = QStringLiteral("session/setOption");

Choice choice(const QString& key, const QString& title, const QString& detail = {}, bool isEnabled = true) {
    return {.key = key, .title = title, .detail = detail, .symbol = {}, .isEnabled = isEnabled};
}

QStringList keys(const QList<Choice>& choices) {
    QStringList keys;
    for (const Choice& each : choices) {
        keys.append(each.key);
    }
    return keys;
}

QStringList values(const QList<OptionChange>& changes) {
    QStringList values;
    for (const OptionChange& each : changes) {
        values.append(each.value);
    }
    return values;
}

QJsonObject acp(const QString& model, const QString& effort, const QString& mode) {
    const auto option = [](const QString& id, const QString& category, const QString& current, const QStringList& offered) {
        QJsonArray options;
        for (const QString& each : offered) {
            options.append(QJsonObject{{QStringLiteral("value"), each}, {QStringLiteral("name"), each}});
        }
        return QJsonObject{{QStringLiteral("id"), id},
                           {QStringLiteral("name"), id},
                           {QStringLiteral("category"), category},
                           {QStringLiteral("type"), QStringLiteral("select")},
                           {QStringLiteral("currentValue"), current},
                           {QStringLiteral("options"), options}};
    };
    return {{QStringLiteral("configOptions"),
             QJsonArray{option(QStringLiteral("model"), QStringLiteral("model"), model, {QStringLiteral("opus"), QStringLiteral("sonnet")}),
                        option(QStringLiteral("effort"), QStringLiteral("thought_level"), effort,
                               {QStringLiteral("low"), QStringLiteral("medium")}),
                        option(QStringLiteral("mode"), QStringLiteral("mode"), mode,
                               {QStringLiteral("plan"), QStringLiteral("auto"), QStringLiteral("bypass")})}}};
}

DraftPlace placeLike(const QString& model, const QString& effort, const QString& mode) {
    return {.runnerId = {},
            .folder = QStringLiteral("/home/someone/notes"),
            .lineId = claude,
            .options = SessionOptions::read(acp(model, effort, mode))};
}

// A runner whose agent offers a new session opus, at medium effort, in auto.
struct Offering {
    Offering() {
        const QJsonObject offered = acp(QStringLiteral("opus"), QStringLiteral("medium"), QStringLiteral("auto"));
        const QJsonArray order{QStringLiteral("plan"), QStringLiteral("auto"), QStringLiteral("bypass")};
        QJsonObject line = FakeRunner::line(QStringLiteral("authenticated"));
        line.insert(u"offered", QJsonObject{{QStringLiteral("acp"), offered}});
        line.insert(u"oversight", QJsonObject{{QStringLiteral("configOptions"), QJsonObject{{QStringLiteral("mode"), order}}}});
        QJsonObject other = FakeRunner::line(QStringLiteral("unauthenticated"));
        other.insert(u"lineId", QStringLiteral("other"));
        other.insert(u"name", QStringLiteral("Other"));
        runner.answers.insert(QStringLiteral("lines/list"), FakeRunner::result({{QStringLiteral("lines"), QJsonArray{line, other}}}));
        runner.answers.insert(QStringLiteral("session/new"),
                              FakeRunner::result({{QStringLiteral("replay"), QStringLiteral("full")},
                                                  {QStringLiteral("acp"), offered},
                                                  {QStringLiteral("session"), FakeRunner::session(QStringLiteral("new"))}}));
        runners = std::make_unique<RunnersStore>(keyring, runner.link(true));
    }

    [[nodiscard]] bool connect() const {
        runners->start();
        return QTest::qWaitFor([this] { return runners->local()->isConnected() && runners->local()->lines().size() == 2; });
    }
    [[nodiscard]] SessionContext context() {
        return {.runners = *runners, .settings = settings, .downloads = downloads, .quickLook = quickLook};
    }
    // The `value` of each option changed, in order.
    [[nodiscard]] QStringList changed() const {
        QStringList changed;
        for (const QJsonObject& params : runner.paramsOf(setOption)) {
            changed.append(params.value(u"value").toString());
        }
        return changed;
    }

    QTemporaryDir folder;
    EmptyKeyring keyring{};
    FakeRunner runner;
    std::unique_ptr<RunnersStore> runners;
    QSettings store{folder.filePath(QStringLiteral("settings.conf")), QSettings::IniFormat};
    SessionSettings settings{store};
    FileDownloads downloads{folder.filePath(QStringLiteral("downloads"))};
    QuickLook quickLook{downloads};
};

} // namespace

// What a new session's lists offer, and what it takes from the session it was opened from.
class NewSessionTests : public QObject {
    Q_OBJECT

private slots:
    void everyWordTypedHasToBeInTheTitleOrTheDetail() {
        // Arrange
        const QList<Choice> choices{choice(QStringLiteral("1"), QStringLiteral("website"), QStringLiteral("/home/me/work/website")),
                                    choice(QStringLiteral("2"), QStringLiteral("website"), QStringLiteral("/home/me/old/website")),
                                    choice(QStringLiteral("3"), QStringLiteral("Café"))};

        // Act
        const QList<Choice> both = Choice::matching(QStringLiteral("WEB work"), choices);
        const QList<Choice> accented = Choice::matching(QStringLiteral("cafe"), choices);
        const QList<Choice> blank = Choice::matching(QStringLiteral("  "), choices);

        // Assert
        QCOMPARE(keys(both), QStringList({QStringLiteral("1")}));
        QCOMPARE(keys(accented), QStringList({QStringLiteral("3")}));
        QCOMPARE(blank, choices);
    }

    void theArrowsPassWhatCannotBeChosenAndStopAtEitherEnd() {
        // Arrange
        ChoiceList list;
        list.setChoices({choice(QStringLiteral("a"), QStringLiteral("a")), choice(QStringLiteral("b"), QStringLiteral("b"), {}, false),
                         choice(QStringLiteral("c"), QStringLiteral("c"))});
        list.setSelected(QStringLiteral("a"));
        QSignalSpy picked(&list, &ChoiceList::picked);

        // Act
        list.move(1);
        const QString past = list.highlighted();
        list.move(1);
        const QString atEnd = list.highlighted();
        list.pick(QStringLiteral("b"));
        const qsizetype unusable = picked.size();
        list.pick(list.highlighted());

        // Assert
        QCOMPARE(past, QStringLiteral("c"));
        QCOMPARE(atEnd, QStringLiteral("c"));
        QCOMPARE(unusable, 0);
        QCOMPARE(picked.constFirst().constFirst().toString(), QStringLiteral("c"));
        QVERIFY(list.highlighted().isEmpty());
    }

    void searchingHighlightsTheFirstMatchAndPickingClearsIt() {
        // Arrange
        ChoiceList list;
        list.setChoices({choice(QStringLiteral("a"), QStringLiteral("notes"), {}, false),
                         choice(QStringLiteral("b"), QStringLiteral("notes")), choice(QStringLiteral("c"), QStringLiteral("garden"))});

        // Act
        list.setQuery(QStringLiteral("note"));
        const QStringList found = list.rows()->keys();
        const QString highlighted = list.highlighted();
        list.pick(highlighted);

        // Assert
        QCOMPARE(found, QStringList({QStringLiteral("a"), QStringLiteral("b")}));
        QCOMPARE(highlighted, QStringLiteral("b"));
        QVERIFY(list.query().isEmpty());
        QCOMPARE(list.rows()->count(), 3);
    }

    void projectsComeMostRecentFirstAfterAChosenFolderThatIsNotOne() {
        // Arrange
        Offering offering;
        QJsonObject older = FakeRunner::project(QStringLiteral("older"), true);
        older.insert(u"updatedAt", QStringLiteral("2026-01-01T00:00:00Z"));
        QJsonObject newer = FakeRunner::project(QStringLiteral("newer"));
        newer.insert(u"updatedAt", QStringLiteral("2026-02-01T00:00:00Z"));
        offering.runner.lists({}, {older, newer});
        QVERIFY(offering.connect());
        SessionDraft draft(*offering.runners, {});
        QTRY_COMPARE(draft.folderChoices().size(), 2);

        // Act
        draft.setFolder(QStringLiteral("/tmp/elsewhere"));
        const QList<Choice> browsed = draft.folderChoices();
        draft.setFolder(QStringLiteral("/home/someone/older"));

        // Assert
        const QStringList projects{QStringLiteral("/home/someone/newer"), QStringLiteral("/home/someone/older")};
        QCOMPARE(keys(browsed), QStringList({QStringLiteral("/tmp/elsewhere")}) + projects);
        QCOMPARE(browsed.constFirst().title, QStringLiteral("elsewhere"));
        QCOMPARE(keys(draft.folderChoices()), projects);
    }

    void anAgentOrARunnerThatCannotBeUsedSaysWhy() {
        // Arrange
        Offering offering;
        const SessionDraft before(*offering.runners, {});
        const QList<Choice> away = before.runnerChoices();
        QVERIFY(offering.connect());

        // Act
        const QList<Choice> agents = before.agentChoices();

        // Assert
        QVERIFY(!away.constFirst().isEnabled);
        QVERIFY(!away.constFirst().detail.isEmpty());
        QVERIFY(before.runnerChoices().constFirst().isEnabled);
        QCOMPARE(before.lineId(), claude);
        QVERIFY(agents.constFirst().isEnabled && agents.constFirst().detail.isEmpty());
        QVERIFY(!agents.constLast().isEnabled && !agents.constLast().detail.isEmpty());
    }

    void aNewSessionTakesTheModelEffortAndModeOfTheOneItWasOpenedFrom() {
        // Arrange
        Offering offering;
        QVERIFY(offering.connect());

        // Act
        SessionDraft draft(*offering.runners, placeLike(QStringLiteral("sonnet"), QStringLiteral("low"), QStringLiteral("plan")));
        const SessionOptions shown = draft.options();
        const QStringList held = values(draft.held());
        draft.hold({.configId = QStringLiteral("model"), .value = QStringLiteral("opus"), .byPerson = false, .isInherited = false});

        // Assert
        QCOMPARE(shown.option(QStringLiteral("model"))->current, QStringLiteral("sonnet"));
        QCOMPARE(shown.option(QStringLiteral("thought_level"))->current, QStringLiteral("low"));
        QCOMPARE(shown.option(QStringLiteral("mode"))->current, QStringLiteral("plan"));
        QCOMPARE(held, QStringList({QStringLiteral("sonnet"), QStringLiteral("low"), QStringLiteral("plan")}));
        // One chosen here takes its place, and still goes first.
        QCOMPARE(values(draft.held()), QStringList({QStringLiteral("opus"), QStringLiteral("low"), QStringLiteral("plan")}));
    }

    void anotherAgentLeavesTheOtherSessionsSettingsBehind() {
        // Arrange
        Offering offering;
        QVERIFY(offering.connect());
        SessionDraft draft(*offering.runners, placeLike(QStringLiteral("sonnet"), QStringLiteral("low"), QStringLiteral("plan")));

        // Act
        draft.setLineId(QStringLiteral("other"));
        draft.setLineId(claude);

        // Assert
        QVERIFY(draft.held().isEmpty());
        QCOMPARE(draft.options().option(QStringLiteral("model"))->current, QStringLiteral("opus"));
    }

    void theFirstSendLeavesBehindAModeWithLessOversight() {
        // Arrange
        Offering offering;
        QVERIFY(offering.connect());
        SessionTab tab(offering.context(), placeLike(QStringLiteral("sonnet"), QStringLiteral("medium"), QStringLiteral("bypass")));
        const QString shown = tab.composer()->mode().current;
        tab.composer()->prompt()->insert(0, 0, QStringLiteral("Write a README"));

        // Act
        tab.composer()->send();
        QTRY_VERIFY(tab.follower() != nullptr);

        // Assert
        QCOMPARE(shown, QStringLiteral("auto"));
        QCOMPARE(offering.changed(), QStringList({QStringLiteral("sonnet"), QStringLiteral("medium")}));
        for (const QJsonObject& change : offering.runner.paramsOf(setOption)) {
            QVERIFY(!change.contains(u"byPerson"));
        }
        const DraftPlace next = tab.placeForAnother();
        QCOMPARE(next.lineId, claude);
        QCOMPARE(next.folder, QStringLiteral("/home/someone/notes"));
        QCOMPARE(next.options.option(QStringLiteral("model"))->current, QStringLiteral("sonnet"));
    }

    void anEffortTheHarnessRefusesDoesNotStopThePromptButAModelDoes() {
        // Arrange
        Offering offering;
        QVERIFY(offering.connect());
        QString refused = QStringLiteral("sonnet");
        offering.runner.answering = [&refused](const QJsonObject& request) -> std::optional<QJsonObject> {
            const bool isRefused = request.value(u"params").toObject().value(u"value").toString() == refused;
            return isRefused ? std::optional(FakeRunner::error(-32602, QStringLiteral("No such value."))) : std::nullopt;
        };
        SessionTab tab(offering.context(), placeLike(QStringLiteral("sonnet"), QStringLiteral("low"), QStringLiteral("plan")));
        tab.composer()->prompt()->insert(0, 0, QStringLiteral("Write a README"));

        // Act
        tab.composer()->send();
        QTRY_VERIFY(!tab.composer()->failure().isEmpty());
        const qsizetype sentWithoutModel = offering.runner.paramsOf(QStringLiteral("session/prompt")).size();
        refused = QStringLiteral("low");
        tab.composer()->send();
        QTRY_VERIFY(tab.follower() != nullptr);

        // Assert
        QCOMPARE(sentWithoutModel, 0);
        QCOMPARE(offering.runner.paramsOf(QStringLiteral("session/prompt")).size(), 1);
        QCOMPARE(offering.changed(),
                 QStringList({QStringLiteral("sonnet"), QStringLiteral("sonnet"), QStringLiteral("low"), QStringLiteral("plan")}));
    }
};

QTEST_MAIN(NewSessionTests)
#include "NewSessionTests.moc"
