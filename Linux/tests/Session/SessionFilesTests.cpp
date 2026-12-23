#include "LongSession.h"
#include "Session/Files/SessionFiles.h"
#include "Session/Transcript/TranscriptImages.h"

#include <QSignalSpy>
#include <QTemporaryDir>

#include <utility>

namespace {

const QByteArray contents = QByteArrayLiteral("a report the agent wrote");

// A runner that has one file, which it sends in chunks of ten bytes.
std::optional<QJsonObject> answerReading(const QJsonObject& request) {
    const QString method = request.value(u"method").toString();
    const QJsonObject params = request.value(u"params").toObject();
    if (method == u"files/read") {
        if (!params.value(u"path").toString().endsWith(u"report.txt")) {
            return FakeRunner::error(ErrorCode::fileUnreadable, QStringLiteral("There's no file at this path."),
                                     {{QStringLiteral("reason"), QStringLiteral("missing")}});
        }
        return FakeRunner::result({{QStringLiteral("readId"), QStringLiteral("r_1")},
                                   {QStringLiteral("name"), QStringLiteral("../.report.txt")},
                                   {QStringLiteral("mimeType"), QStringLiteral("text/plain")},
                                   {QStringLiteral("size"), contents.size()},
                                   {QStringLiteral("chunkSize"), 10}});
    }
    if (method == u"files/readChunk") {
        const QByteArray chunk = contents.mid(params.value(u"offset").toInt(), 10);
        return FakeRunner::result({{QStringLiteral("data"), QString::fromLatin1(chunk.toBase64())}});
    }
    return std::nullopt;
}

} // namespace

class SessionFilesTests : public QObject {
    Q_OBJECT

private slots:
    void aFileOnAnotherComputerArrivesWholeUnderASafeName() {
        // Arrange
        LongSession session;
        QVERIFY(session.open());
        session.runner.answering = answerReading;
        const QTemporaryDir folder;
        FileDownloads downloads(folder.path());
        QList<double> progress;
        connect(&downloads, &FileDownloads::changed, this, [&downloads, &progress] {
            const QList<FileDownload> running = downloads.of(LongSession::id());
            if (!running.isEmpty()) {
                progress.append(running.constFirst().fraction());
            }
        });

        // Act
        const std::optional<QString> path =
            QCoro::waitFor(downloads.download(QStringLiteral("/p/report.txt"), LongSession::id(), session.runners->local()->connection()));

        // Assert
        QVERIFY(path.has_value());
        QFile file(*path);
        QVERIFY(file.open(QIODevice::ReadOnly));
        QCOMPARE(file.readAll(), contents);
        QVERIFY(QFileInfo(*path).canonicalFilePath().startsWith(QFileInfo(folder.path()).canonicalFilePath()));
        QVERIFY(!QFileInfo(*path).isHidden());
        QCOMPARE(file.permissions() & (QFile::ReadGroup | QFile::ReadOther | QFile::ExeOwner), QFile::Permissions());
        QCOMPARE(progress.constLast(), 1.0);
        QVERIFY(downloads.of(LongSession::id()).isEmpty());
    }

    void aFileThatCantBeReadSaysWhy() {
        // Arrange
        LongSession session;
        QVERIFY(session.open());
        session.runner.answering = answerReading;
        const QTemporaryDir folder;
        FileDownloads downloads(folder.path());

        // Act
        const std::optional<QString> path =
            QCoro::waitFor(downloads.download(QStringLiteral("/p/missing.pdf"), LongSession::id(), session.runners->local()->connection()));

        // Assert
        QVERIFY(!path);
        QCOMPARE(downloads.of(LongSession::id()).constFirst().failure, QStringLiteral("There’s no file at this path: /p/missing.pdf"));
        QVERIFY(downloads.of(QStringLiteral("claude:other")).isEmpty());
    }

    void aStoppedDownloadLeavesNothing() {
        // Arrange
        LongSession session;
        QVERIFY(session.open());
        session.runner.answering = answerReading;
        const QTemporaryDir folder;
        FileDownloads downloads(folder.path());
        connect(&downloads, &FileDownloads::changed, this, [&downloads] {
            const QList<FileDownload> running = downloads.of(LongSession::id());
            if (!running.isEmpty() && running.constFirst().received > 0) {
                downloads.cancel(running.constFirst().id);
            }
        });

        // Act
        const std::optional<QString> path =
            QCoro::waitFor(downloads.download(QStringLiteral("/p/report.txt"), LongSession::id(), session.runners->local()->connection()));

        // Assert
        QVERIFY(!path);
        QVERIFY(downloads.of(LongSession::id()).isEmpty());
        for (const QFileInfo& each : QDir(folder.path()).entryInfoList(QDir::Dirs | QDir::NoDotAndDotDot)) {
            QVERIFY(QDir(each.absoluteFilePath()).isEmpty());
        }
    }

    void onlyAPictureIsReadForTheTranscript() {
        // Arrange
        LongSession session;
        QVERIFY(session.open());
        const QTemporaryDir folder;
        FileDownloads downloads(folder.filePath(QStringLiteral("downloads")));
        QuickLook quickLook(downloads);
        SessionFiles files(*session.follower, downloads, quickLook);
        QImage(2, 2, QImage::Format_RGB32).save(folder.filePath(QStringLiteral("shot.png")));
        QFile text(folder.filePath(QStringLiteral("notes.txt")));
        QVERIFY(text.open(QIODevice::WriteOnly));
        text.write("not a picture");
        text.close();
        const auto load = [&files, &folder](const QString& name) {
            return QCoro::waitFor(files.loadImage(QStringLiteral("1"), folder.filePath(name))).value(u"type").toString();
        };

        // Assert
        QCOMPARE(load(QStringLiteral("shot.png")), QStringLiteral("imageLoaded"));
        QCOMPARE(load(QStringLiteral("notes.txt")), QStringLiteral("imageFailed"));
        QCOMPARE(load(QStringLiteral("missing.png")), QStringLiteral("imageFailed"));
        QCOMPARE(files.resolve(QStringLiteral("build/../a.txt")), QStringLiteral("/home/someone/notes/a.txt"));
    }

    void aMissingImageNamesThePathItTried() {
        // Arrange
        LongSession session;
        QVERIFY(session.open());
        const QTemporaryDir folder;
        FileDownloads downloads(folder.path());
        QuickLook quickLook(downloads);
        SessionFiles files(*session.follower, downloads, quickLook);

        // Act
        const QJsonObject answer = QCoro::waitFor(files.loadImage(QStringLiteral("1"), QStringLiteral("shot.png")));

        // Assert
        QCOMPARE(answer.value(u"type").toString(), QStringLiteral("imageFailed"));
        QCOMPARE(answer.value(u"message").toString(), QStringLiteral("There’s no file at this path: /home/someone/notes/shot.png"));
    }

    void quickLookShowsOnlyAnImage() {
        // Arrange
        LongSession session;
        QVERIFY(session.open());
        const QTemporaryDir folder;
        FileDownloads downloads(folder.filePath(QStringLiteral("downloads")));
        QuickLook quickLook(downloads);
        SessionFiles files(*session.follower, downloads, quickLook);
        const QSignalSpy shown(&quickLook, &QuickLook::requested);
        QImage(3, 2, QImage::Format_RGB32).save(folder.filePath(QStringLiteral("shot.png")));
        QFile drawing(folder.filePath(QStringLiteral("drawing.png")));
        QVERIFY(drawing.open(QIODevice::WriteOnly));
        drawing.write("<svg xmlns=\"http://www.w3.org/2000/svg\"><script>alert(1)</script></svg>");
        drawing.close();

        // Act
        files.quickLook(folder.filePath(QStringLiteral("shot.png")));
        files.quickLook(folder.filePath(QStringLiteral("drawing.png")));
        files.quickLook(folder.filePath(QStringLiteral("drawing.svg")));

        // Assert
        QTRY_COMPARE(downloads.of(LongSession::id()).size(), 1);
        QCOMPARE(downloads.of(LongSession::id()).constFirst().failure, TranscriptImages::notAnImage());
        QCOMPARE(shown.size(), 1);
        QCOMPARE(quickLook.name(), QStringLiteral("shot.png"));
        QVERIFY(files.isImage(QStringLiteral("screens/Shot.JPG")));
        QVERIFY(!files.isImage(QStringLiteral("drawing.svg")));
    }
};

QTEST_MAIN(SessionFilesTests)
#include "SessionFilesTests.moc"
