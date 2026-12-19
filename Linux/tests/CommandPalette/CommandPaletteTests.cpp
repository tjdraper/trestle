#include "CommandPalette/CommandPaletteSearch.h"

#include <QTemporaryDir>
#include <QtTest>

namespace {

const QDateTime now = QDateTime::fromSecsSinceEpoch(978307200, QTimeZone::UTC);

CommandPaletteItem item(const QString& title, bool isListedBeforeTyping = true) {
    return {title, title, {}, {}, isListedBeforeTyping};
}

QStringList titles(const QString& query, const QList<CommandPaletteItem>& items, const SearchPickHistory& history = {}) {
    QStringList titles;
    for (const qsizetype position : CommandPaletteSearch(items).rank(query, history, now)) {
        titles.append(items.at(position).title);
    }
    return titles;
}

QString s(const char* text) {
    return QString::fromUtf8(text);
}

std::optional<int> score(const char* query, const FuzzyMatcher& matcher) {
    return matcher.score(FuzzyMatcher::fold(s(query)));
}

const QString safari = s("/work/safari");
const QString slack = s("/work/slack");
const QDateTime start = now;

QDateTime after(double halfLives) {
    return start.addMSecs(static_cast<qint64>(halfLives * SearchPickHistory::halfLifeSeconds * 1000));
}

} // namespace

class CommandPaletteTests : public QObject {
    Q_OBJECT

private slots:
    void listsCommandsInMenuOrderBeforeAnythingIsTyped() {
        // Arrange
        const QList<CommandPaletteItem> items = {item(QStringLiteral("New Tab")), item(QStringLiteral("Open…")),
                                                 item(QStringLiteral("main"), false)};

        // Act
        const QStringList listed = titles({}, items);

        // Assert
        QCOMPARE(listed, QStringList({QStringLiteral("New Tab"), QStringLiteral("Open…")}));
    }

    void listsRecentlyUsedCommandsFirst() {
        // Arrange
        const QList<CommandPaletteItem> items = {item(QStringLiteral("New Tab")), item(QStringLiteral("Open…")),
                                                 item(QStringLiteral("Close"))};
        SearchPickHistory history;
        history.record({}, QStringLiteral("Close"), now);

        // Act
        const QStringList listed = titles({}, items, history);

        // Assert
        QCOMPARE(listed, QStringList({QStringLiteral("Close"), QStringLiteral("New Tab"), QStringLiteral("Open…")}));
    }

    void aSearchFindsJumpsToo() {
        // Arrange
        const QList<CommandPaletteItem> items = {item(QStringLiteral("Show Sidebar")), item(QStringLiteral("main"), false)};

        // Act
        const QStringList listed = titles(QStringLiteral("main"), items);

        // Assert
        QCOMPARE(listed, QStringList({QStringLiteral("main")}));
    }

    void leavesOutWhatDoesntHaveTheLettersInOrder() {
        // Arrange
        const QList<CommandPaletteItem> items = {item(QStringLiteral("Remove All Missing Repositories")),
                                                 item(QStringLiteral("Show Git Log"))};

        // Act
        const QStringList listed = titles(QStringLiteral("sgl"), items);

        // Assert
        QCOMPARE(listed, QStringList({QStringLiteral("Show Git Log")}));
    }

    void aCommandPickedForASearchComesFirstForIt() {
        // Arrange
        const QList<CommandPaletteItem> items = {item(QStringLiteral("Show Sidebar")), item(QStringLiteral("Show Toolbar"))};
        SearchPickHistory history;
        history.record(QStringLiteral("show"), QStringLiteral("Show Toolbar"), now);

        // Act
        const QStringList listed = titles(QStringLiteral("show"), items, history);

        // Assert
        QCOMPARE(listed, QStringList({QStringLiteral("Show Toolbar"), QStringLiteral("Show Sidebar")}));
    }

    void matchesLettersInOrderAnywhereInTheName() {
        // Arrange
        const FuzzyMatcher matcher(s("Safari"));

        // Act
        const std::optional<int> inOrder = score("sfr", matcher);
        const std::optional<int> outOfOrder = score("rfs", matcher);

        // Assert
        QVERIFY(inOrder.has_value());
        QVERIFY(!outOfOrder.has_value());
    }

    void matchesTheStartsOfWords() {
        // Act
        const std::optional<int> result = score("vsc", FuzzyMatcher(s("Visual Studio Code")));

        // Assert
        QVERIFY(result.has_value());
    }

    void ranksWordStartsAboveLettersInsideWords() {
        // Act
        const std::optional<int> wordStarts = score("vsc", FuzzyMatcher(s("Visual Studio Code")));
        const std::optional<int> insideWords = score("vsc", FuzzyMatcher(s("Movies Scene")));

        // Assert
        QVERIFY(insideWords.has_value());
        QVERIFY(wordStarts > insideWords);
    }

    void ranksAPrefixAboveScatteredLetters() {
        // Act
        const std::optional<int> prefix = score("saf", FuzzyMatcher(s("Safari")));
        const std::optional<int> scattered = score("saf", FuzzyMatcher(s("Screen Sharing Assistant Framework")));

        // Assert
        QVERIFY(scattered.has_value());
        QVERIFY(prefix > scattered);
    }

    void treatsCamelCaseHumpsAsWordStarts() {
        // Act
        const std::optional<int> camelCase = score("tee", FuzzyMatcher(s("TextEdit")));
        const std::optional<int> plain = score("tee", FuzzyMatcher(s("Textedit")));

        // Assert
        QVERIFY(plain.has_value());
        QVERIFY(camelCase > plain);
    }

    void ignoresCaseAccentsAndSpaces() {
        // Act
        const std::optional<int> result = score("ECL no", FuzzyMatcher(s("Éclair Notes")));

        // Assert
        QVERIFY(result.has_value());
    }

    // Linux file systems keep a name as it was typed, so an accent can arrive as a letter of its own.
    void anAccentWrittenAsALetterOfItsOwnMatchesTheSameAndLeavesTheWordWhole() {
        // Arrange
        const FuzzyMatcher composed(s("Café Menu"));
        const FuzzyMatcher decomposed(s("Cafe\u0301 Menu"));

        // Act
        const std::optional<int> composedScore = score("cafem", composed);
        const std::optional<int> decomposedScore = score("cafem", decomposed);

        // Assert
        QVERIFY(composedScore.has_value());
        QCOMPARE(decomposedScore, composedScore);
    }

    void boostsItemsPickedForTheSameTerm() {
        // Arrange
        SearchPickHistory history;
        history.record(s("saf"), safari, start);

        // Act
        const QHash<QString, double> boosts = history.boosts(s("saf"), start);

        // Assert
        QCOMPARE(boosts, (QHash<QString, double>{{safari, 1.0}}));
    }

    void boostsItemsPickedForLongerTermsLess() {
        // Arrange
        SearchPickHistory history;
        history.record(s("saf"), safari, start);
        history.record(s("s"), slack, start);

        // Act
        const QHash<QString, double> boosts = history.boosts(s("s"), start);

        // Assert
        QVERIFY(boosts.value(slack) > boosts.value(safari));
        QVERIFY(boosts.value(safari) > 0);
    }

    void ignoresTermsThatDontStartWithTheQuery() {
        // Arrange
        SearchPickHistory history;
        history.record(s("saf"), safari, start);

        // Act
        const QHash<QString, double> boosts = history.boosts(s("sl"), start);

        // Assert
        QVERIFY(boosts.isEmpty());
    }

    void recentPicksOutweighOlderOnes() {
        // Arrange
        SearchPickHistory history;
        history.record(s("s"), safari, start);
        history.record(s("s"), safari, start);
        history.record(s("s"), slack, after(2));

        // Act
        const QHash<QString, double> boosts = history.boosts(s("s"), after(2));

        // Assert
        QVERIFY(boosts.value(slack) > boosts.value(safari));
    }

    void forgetsPicksThatHaveFadedAway() {
        // Arrange
        SearchPickHistory history;
        history.record(s("saf"), safari, start);

        // Act
        history.record(s("sl"), slack, after(5));

        // Assert
        QCOMPARE(history.entries().size(), 1);
        QCOMPARE(history.entries().first().item, slack);
    }

    void weighsEachItemAcrossEveryTerm() {
        // Arrange
        SearchPickHistory history;
        history.record(QString(), safari, start);
        history.record(s("saf"), safari, start);
        history.record(QString(), slack, start);

        // Act
        const QHash<QString, double> weights = history.weights(start);

        // Assert
        QVERIFY(weights.value(safari) > weights.value(slack));
    }

    void picksWithNothingTypedBoostNoTerm() {
        // Arrange
        SearchPickHistory history;
        history.record(QString(), safari, start);

        // Act
        const QHash<QString, double> boosts = history.boosts(s("s"), start);

        // Assert
        QVERIFY(boosts.isEmpty());
    }

    void theHistorySurvivesBeingSavedAndRead() {
        // Arrange
        const QTemporaryDir folder;
        const QString path = folder.filePath(s("history.json"));
        SearchPickHistory history;
        history.record(s("saf"), safari, after(0.25));
        history.record(QString(), slack, after(0.5));

        // Act
        history.save(path);
        const SearchPickHistory read = SearchPickHistory::read(path);

        // Assert
        QCOMPARE(read, history);
    }

    // As the Mac's JSONEncoder writes it, with the date as seconds since 2001.
};

QTEST_GUILESS_MAIN(CommandPaletteTests)
#include "CommandPaletteTests.moc"
