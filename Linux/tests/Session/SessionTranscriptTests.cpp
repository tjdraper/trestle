#include "LongSession.h"
#include "Session/Transcript/TranscriptAppearance.h"
#include "Session/Transcript/TranscriptImages.h"
#include "Session/Transcript/TranscriptUpdates.h"

#include <QSettings>
#include <QTemporaryDir>

#include <utility>

namespace {

// What a page was sent.
struct Page {
    explicit Page(TranscriptUpdates& updates) {
        QObject::connect(&updates, &TranscriptUpdates::send, &updates, [this](const QJsonObject& message) { messages.append(message); });
    }

    [[nodiscard]] QStringList types() const {
        QStringList types;
        for (const QJsonObject& message : messages) {
            types.append(message.value(u"type").toString());
        }
        return types;
    }
    [[nodiscard]] static QList<int> numbers(const QJsonObject& message) {
        QList<TranscriptEvent> events;
        for (const auto& event : message.value(u"messages").toArray()) {
            events.append(event.toObject());
        }
        return LongSession::numbers(events);
    }

    QList<QJsonObject> messages;
};

} // namespace

class SessionTranscriptTests : public QObject {
    Q_OBJECT

private slots:
    void theRestOfASessionLoadsOnlyOnceAPageShowsItNearestFirst() {
        // Arrange
        LongSession session;
        QVERIFY(session.open());
        QTest::qWait(20);
        const qsizetype askedBefore = session.pieces().size();
        const QList<int> atFirst = LongSession::numbers(session.follower->transcript().newest().events);

        // Act
        session.follower->setHasPage();
        QTRY_VERIFY(session.follower->transcript().newest().earlier.isEmpty());

        // Assert
        QCOMPARE(askedBefore, 0);
        QCOMPARE(atFirst, LongSession::range(91, 100));
        QCOMPARE(LongSession::numbers(session.follower->transcript().newest().events), LongSession::range(1, 100));
        QCOMPARE(session.runner.paramsOf(QStringLiteral("session/open")).constFirst().value(u"tail").toInt(), 65536);
        QStringList before;
        for (const QJsonObject& params : session.runner.paramsOf(QStringLiteral("session/earlier"))) {
            before.append(params.value(u"before").toString());
        }
        QCOMPARE(before, QStringList({QStringLiteral("s1:91"), QStringLiteral("s1:71"), QStringLiteral("s1:51"), QStringLiteral("s1:31"),
                                      QStringLiteral("s1:11")}));
    }

    void aRunnerWithoutPiecesSendsTheWholeSession() {
        // Arrange
        LongSession session(false);

        // Act
        QVERIFY(session.open());
        session.follower->setHasPage();
        QTest::qWait(20);

        // Assert
        QCOMPARE(LongSession::numbers(session.follower->transcript().newest().events), LongSession::range(1, 100));
        QVERIFY(!session.runner.paramsOf(QStringLiteral("session/open")).constFirst().contains(u"tail"));
        QVERIFY(session.pieces().isEmpty());
    }

    void whatStandsFromBeforeTheEndShowsAtOnceAndIsntDrawn() {
        // Arrange
        LongSession session;
        const QJsonObject asked{{QStringLiteral("sessionId"), LongSession::id()},
                                {QStringLiteral("position"), QStringLiteral("s1:5")},
                                {QStringLiteral("permissionId"), QStringLiteral("pr_1")}};
        const QJsonObject usage{{QStringLiteral("sessionId"), LongSession::id()},
                                {QStringLiteral("position"), QStringLiteral("s1:6")},
                                {QStringLiteral("update"), QJsonObject{{QStringLiteral("sessionUpdate"), QStringLiteral("usage_update")},
                                                                       {QStringLiteral("used"), 52000},
                                                                       {QStringLiteral("size"), 200000}}}};
        session.standing = {
            QJsonObject{{QStringLiteral("method"), QStringLiteral("permission/requested")}, {QStringLiteral("params"), asked}},
            QJsonObject{{QStringLiteral("method"), QStringLiteral("session/event")}, {QStringLiteral("params"), usage}}};

        // Act
        QVERIFY(session.open());

        // Assert
        QCOMPARE(session.follower->waiting().size(), 1);
        QCOMPARE(session.follower->info().usage->used, 52000);
        QCOMPARE(session.follower->transcript().newest().events.size(), 10);
    }

    void aJumpGoesAheadOfTheRestAndTheGapFillsInAfterwards() {
        // Arrange
        LongSession session;
        QVERIFY(session.open());
        std::optional<SessionTranscript::Jumped> jumped;
        connect(session.follower.get(), &SessionFollower::transcriptChanged, this, [&jumped](const SessionTranscript::Change& change) {
            if (const auto* each = std::get_if<SessionTranscript::Jumped>(&change)) {
                jumped = *each;
            }
        });

        // Act
        session.follower->setWants({.jump = SessionTranscript::Target{QStringLiteral("m_20")}, .images = {}});
        session.follower->setHasPage();
        QTRY_VERIFY(session.follower->transcript().newest().earlier.isEmpty());

        // Assert
        QCOMPARE(session.pieces().constFirst().value(u"method").toString(), QStringLiteral("session/part"));
        QVERIFY(jumped && jumped->gap && jumped->more);
        QCOMPARE(LongSession::numbers(jumped->events), LongSession::range(18, 37));
        QCOMPARE(session.pieces().at(1).value(u"params").toObject().value(u"after").toString(), QStringLiteral("s1:37"));
        QCOMPARE(LongSession::numbers(session.follower->transcript().newest().events), LongSession::range(1, 100));
        QVERIFY(!session.follower->transcript().jumpedTo());
    }

    void aMessageTheSessionDoesntHaveEndsTheJumpAndTheRestStillLoads() {
        // Arrange
        LongSession session;
        QVERIFY(session.open());

        // Act
        session.follower->setWants({.jump = SessionTranscript::Target{QStringLiteral("m_1000")}, .images = {}});
        session.follower->setHasPage();
        QTRY_VERIFY(session.follower->transcript().newest().earlier.isEmpty());

        // Assert
        QVERIFY(!session.follower->wants().jump);
    }

    void anImageLoadsInPartsAheadOfTheRestOfTheSession() {
        // Arrange
        LongSession session;
        QVERIFY(session.open());
        QHash<QString, std::optional<QByteArray>> images;
        connect(session.follower.get(), &SessionFollower::imageReceived, this,
                [&images](const QString& id, const std::optional<QByteArray>& data) { images.insert(id, data); });

        // Act
        session.follower->setWants({.jump = std::nullopt, .images = {QStringLiteral("held"), QStringLiteral("gone")}});
        session.follower->setHasPage();
        QTRY_VERIFY(session.follower->transcript().newest().earlier.isEmpty());

        // Assert
        QCOMPARE(images.value(QStringLiteral("held")), std::optional(QByteArrayLiteral("image bytes")));
        QVERIFY(images.contains(QStringLiteral("gone")));
        QVERIFY(!images.value(QStringLiteral("gone")));
        for (int index = 0; index < 3; ++index) {
            QCOMPARE(session.pieces().at(index).value(u"method").toString(), QStringLiteral("session/image"));
        }
    }

    void aSessionSentAgainReplacesWhatWasThere() {
        // Arrange
        LongSession session;
        QVERIFY(session.open());

        // Act
        session.runner.notify(QStringLiteral("session/reset"), {{QStringLiteral("session"), FakeRunner::session(QStringLiteral("long"))},
                                                                {QStringLiteral("reason"), QStringLiteral("takenOver")}});
        session.runner.notify(QStringLiteral("session/event"), LongSession::params(3));
        session.runner.notify(QStringLiteral("session/caughtUp"), {{QStringLiteral("sessionId"), LongSession::id()}});

        // Assert
        QTRY_COMPARE(LongSession::numbers(session.follower->transcript().newest().events), QList<int>({3}));
    }

    void theLastTurnIsDrawnFirstThenWhatsAboveItOnceItsOnScreen() {
        // Arrange
        LongSession session(false);
        QVERIFY(session.open());
        TranscriptUpdates updates(*session.follower);
        Page page(updates);

        // Act
        updates.pageLoaded();
        const QList<QJsonObject> opening = page.messages;
        const QStringList openingTypes = page.types();
        updates.painted();

        // Assert
        QCOMPARE(openingTypes, QStringList({QStringLiteral("clear"), QStringLiteral("events"), QStringLiteral("caughtUp")}));
        QVERIFY(opening.at(0).value(u"more").toBool());
        QCOMPARE(Page::numbers(opening.at(1)), LongSession::range(91, 100));
        QCOMPARE(page.types().constLast(), QStringLiteral("earlier"));
        QCOMPARE(Page::numbers(page.messages.constLast()), LongSession::range(1, 90));
        QVERIFY(!page.messages.constLast().value(u"more").toBool());
        QVERIFY(!updates.isWaiting());
    }

    void eventsAndPiecesReachThePageInTheOrderTheyCame() {
        // Arrange
        LongSession session;
        session.holdsEarlier = true;
        QVERIFY(session.open());
        TranscriptUpdates updates(*session.follower);
        Page page(updates);
        updates.pageLoaded();
        updates.painted();
        page.messages.clear();

        // Act
        session.runner.notify(QStringLiteral("session/event"), LongSession::params(101));
        QTRY_COMPARE(session.follower->transcript().newest().events.size(), 11);
        session.follower->receivePiece(
            {.events = {TranscriptEvent{{QStringLiteral("params"), LongSession::params(90)}}}, .earlier = LongSession::position(90)},
            SessionTranscript::Place::Newest);

        // Assert
        QTRY_COMPARE(page.messages.size(), 2);
        QCOMPARE(page.types(), QStringList({QStringLiteral("events"), QStringLiteral("earlier")}));
        QCOMPARE(Page::numbers(page.messages.constFirst()), QList<int>({101}));
    }

    void thePageLoadedAgainGetsEverythingTheFollowerHas() {
        // Arrange
        LongSession session;
        session.holdsEarlier = true;
        QVERIFY(session.open());
        TranscriptUpdates updates(*session.follower);
        Page page(updates);
        updates.pageLoaded();
        updates.painted();
        page.messages.clear();

        // Act
        updates.pageEnded();
        const bool waited = updates.isWaiting();
        updates.pageLoaded();

        // Assert
        QVERIFY(waited);
        QCOMPARE(page.types(), QStringList({QStringLiteral("clear"), QStringLiteral("events")}));
        QCOMPARE(page.messages.constFirst().value(u"title").toString(), QStringLiteral("long"));
        QCOMPARE(Page::numbers(page.messages.constLast()), LongSession::range(91, 100));
    }

    void aSearchResultFurtherBackShowsOnceItsPartHasLoaded() {
        // Arrange
        LongSession session;
        session.holdsEarlier = true;
        QVERIFY(session.open());
        TranscriptUpdates updates(*session.follower);
        Page page(updates);
        updates.goTo({QStringLiteral("m_20")});
        updates.pageLoaded();
        const qsizetype drawnBefore = page.messages.size();

        // Act
        session.follower->setHasPage();
        QTRY_VERIFY(page.types().contains(QStringLiteral("caughtUp")));

        // Assert
        QCOMPARE(drawnBefore, 0);
        QCOMPARE(page.types().first(3), QStringList({QStringLiteral("clear"), QStringLiteral("events"), QStringLiteral("part")}));
        QVERIFY(page.messages.at(1).value(u"hold").toBool());
        QCOMPARE(page.messages.at(2).value(u"messageId").toString(), QStringLiteral("m_20"));
    }

    void onlyImagesOverHttpsFromTheHostAskedForAreFetched() {
        // Arrange
        const QUrl asked(QStringLiteral("https://example.com/a.png"));
        TranscriptImages images;

        // Act
        const QJsonObject plain = QCoro::waitFor(images.load(QStringLiteral("1"), QStringLiteral("http://example.com/a.png")));
        const QJsonObject local = QCoro::waitFor(images.load(QStringLiteral("2"), QStringLiteral("file:///etc/hostname")));

        // Assert
        QVERIFY(TranscriptImages::allows(QUrl(QStringLiteral("https://example.com/b.png")), asked));
        QVERIFY(!TranscriptImages::allows(QUrl(QStringLiteral("https://elsewhere.example/b.png")), asked));
        QVERIFY(!TranscriptImages::allows(QUrl(QStringLiteral("http://example.com/b.png")), asked));
        QCOMPARE(plain.value(u"type").toString(), QStringLiteral("imageFailed"));
        QCOMPARE(local.value(u"type").toString(), QStringLiteral("imageFailed"));
        QVERIFY(!TranscriptImages::draws(QStringLiteral("image/svg+xml")));
    }

    void theThemeReachesThePage() {
        // Arrange
        const QTemporaryDir folder;
        QSettings store(folder.filePath(QStringLiteral("settings.conf")), QSettings::IniFormat);
        SessionSettings settings(store);
        settings.setTextSize(500);
        const QVariantMap colors{{QStringLiteral("text"), QColor(10, 20, 30)}, {QStringLiteral("content"), QColor(Qt::white)}};

        // Act
        const QJsonObject message = TranscriptAppearance::message(true, colors, QStringLiteral("medium"), settings);

        // Assert
        const QJsonObject properties = message.value(u"properties").toObject();
        QCOMPARE(message.value(u"colorScheme").toString(), QStringLiteral("dark"));
        QCOMPARE(properties.value(u"--text").toString(), QStringLiteral("rgba(10, 20, 30, 1.000)"));
        QCOMPARE(properties.value(u"--content-width").toString(), QStringLiteral("860px"));
        QCOMPARE(properties.value(u"--font-size").toString(), QStringLiteral("32px"));
    }
};

QTEST_MAIN(SessionTranscriptTests)
#include "SessionTranscriptTests.moc"
