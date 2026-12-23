#include "Runners/ThisComputer/RunnerFiles.h"
#include "Updates/Appcast.h"
#include "Updates/ReleaseNotes.h"
#include "Updates/UpdateSignature.h"

#include <QDir>
#include <QFile>
#include <QTemporaryDir>
#include <QTest>
#include <QTextBlock>
#include <QTextDocument>

#include <array>
#include <memory>
#include <openssl/evp.h>

namespace {

const QByteArray feed = "<?xml version='1.0' encoding='UTF-8'?>\n"
                        "<rss xmlns:sparkle='http://www.andymatuschak.org/xml-namespaces/sparkle' version='2.0'>\n"
                        "    <channel>\n"
                        "        <title>Trestle for Linux</title>\n"
                        "        <item>\n"
                        "            <sparkle:version>2026.9</sparkle:version>\n"
                        "            <description sparkle:format='markdown'><![CDATA[### Added\n\n"
                        "- Faster & <b>smaller</b>\n]]></description>\n"
                        "            <enclosure sparkle:os='linux-x86_64' url='https://example.com/Trestle-2026.9-x86_64.AppImage' "
                        "length='10' sparkle:edSignature='c2ln'/>\n"
                        "            <enclosure sparkle:os='linux-aarch64' url='https://example.com/Trestle-2026.9-aarch64.AppImage' "
                        "length='11' sparkle:edSignature='c2ln'/>\n"
                        "        </item>\n"
                        "        <item>\n"
                        "            <sparkle:version>2026.10</sparkle:version>\n"
                        "            <enclosure sparkle:os='linux-aarch64' url='https://example.com/Trestle-2026.10-aarch64.AppImage' "
                        "length='12' sparkle:edSignature='c2ln'/>\n"
                        "        </item>\n"
                        "    </channel>\n"
                        "</rss>\n";

// A key made for the test, and what it signs, as Sparkle's sign_update would.
struct TestKey {
    QString publicKey;
    std::unique_ptr<EVP_PKEY, decltype(&EVP_PKEY_free)> key{nullptr, EVP_PKEY_free};

    TestKey() {
        key.reset(EVP_PKEY_Q_keygen(nullptr, nullptr, "ED25519"));
        std::array<unsigned char, 32> bytes{};
        size_t size = bytes.size();
        EVP_PKEY_get_raw_public_key(key.get(), bytes.data(), &size);
        publicKey = QString::fromLatin1(QByteArray(reinterpret_cast<const char*>(bytes.data()), static_cast<qsizetype>(size)).toBase64());
    }

    [[nodiscard]] QString sign(const QByteArray& message) const {
        const std::unique_ptr<EVP_MD_CTX, decltype(&EVP_MD_CTX_free)> context(EVP_MD_CTX_new(), EVP_MD_CTX_free);
        std::array<unsigned char, 64> signature{};
        size_t size = signature.size();
        EVP_DigestSignInit(context.get(), nullptr, nullptr, nullptr, key.get());
        EVP_DigestSign(context.get(), signature.data(), &size, reinterpret_cast<const unsigned char*>(message.constData()),
                       static_cast<size_t>(message.size()));
        return QString::fromLatin1(QByteArray(reinterpret_cast<const char*>(signature.data()), static_cast<qsizetype>(size)).toBase64());
    }
};

void write(const QString& path, const QByteArray& contents, bool isExecutable = false) {
    QDir().mkpath(QFileInfo(path).absolutePath());
    QFile file(path);
    QVERIFY(file.open(QIODevice::WriteOnly));
    file.write(contents);
    file.close();
    if (isExecutable) {
        file.setPermissions(file.permissions() | QFile::ExeOwner);
    }
}

QByteArray read(const QString& path) {
    QFile file(path);
    return file.open(QIODevice::ReadOnly) ? file.readAll() : QByteArray();
}

bool hasImage(const QTextDocument& document) {
    for (QTextBlock block = document.begin(); block.isValid(); block = block.next()) {
        for (auto each = block.begin(); !each.atEnd(); ++each) {
            if (each.fragment().charFormat().isImageFormat()) {
                return true;
            }
        }
    }
    return document.toHtml().contains(u"<img");
}

} // namespace

class UpdatesTests : public QObject {
    Q_OBJECT

private slots:
    void theFeedKeepsOnlyThisArchitecturesDownloads() {
        // Act
        const QList<Appcast::Item> items = Appcast::parse(feed, QStringLiteral("x86_64"));

        // Assert
        QCOMPARE(items.size(), 1);
        QCOMPARE(items.first().version, QStringLiteral("2026.9"));
        QCOMPARE(items.first().download, QUrl(QStringLiteral("https://example.com/Trestle-2026.9-x86_64.AppImage")));
        QCOMPARE(items.first().length, 10);
        QCOMPARE(items.first().notes, QStringLiteral("### Added\n\n- Faster & <b>smaller</b>"));
    }

    void htmlInTheNotesShowsAsText() {
        // Arrange
        QTextDocument document;

        // Act
        ReleaseNotes::read(document, QStringLiteral("- One <img src=\"https://example.com/a.png\"> **two**\n\n<h1>three</h1>\n"), Qt::blue);

        // Assert
        QCOMPARE(document.toPlainText().simplified(), QStringLiteral("One <img src=\"https://example.com/a.png\"> two <h1>three</h1>"));
        QVERIFY(!hasImage(document));
    }

    void imagesInTheNotesGiveWayToTheirDescriptions() {
        // Arrange
        QTextDocument document;

        // Act
        ReleaseNotes::read(
            document,
            QStringLiteral("![the new tab](https://example.com/a.png) and [![a badge](file:///b.png)](https://example.com)\n\n"
                           "![three][c]\n\n[c]: https://example.com/c.png\n"),
            Qt::blue);

        // Assert
        QCOMPARE(document.toPlainText().simplified(), QStringLiteral("the new tab and a badge three"));
        QVERIFY(!hasImage(document));
    }

    void theNewestUpdateIsComparedByNumber() {
        // Arrange
        const QList<Appcast::Item> items = Appcast::parse(feed, QStringLiteral("aarch64"));

        // Act
        const std::optional<Appcast::Item> newest = Appcast::newest(items, QStringLiteral("2026.9"));

        // Assert
        QVERIFY(newest.has_value());
        QCOMPARE(newest->version, QStringLiteral("2026.10"));
        QVERIFY(!Appcast::newest(items, QStringLiteral("2026.10")).has_value());
    }

    void onlyAReleaseCountsAsNewer() {
        QVERIFY(Appcast::isNewerRelease(QStringLiteral("2026.9"), QStringLiteral("2026.8.1")));
        QVERIFY(!Appcast::isNewerRelease(QStringLiteral("2026.8"), QStringLiteral("2026.8")));
        QVERIFY(!Appcast::isNewerRelease(QStringLiteral("2026.9"), QStringLiteral("dev")));
        QVERIFY(!Appcast::isNewerRelease(QStringLiteral("2026.9"), QStringLiteral("2026.8-4-gabc123")));
        QVERIFY(!Appcast::isNewerRelease(QStringLiteral("0.1.0"), QStringLiteral("2026.8")));
    }

    void aSignatureFromTheUpdateKeyIsAccepted() {
        // Arrange
        const TestKey key;
        const QByteArray update = "an AppImage";

        // Act
        const bool isValid = UpdateSignature::isValid(update, key.sign(update), key.publicKey);

        // Assert
        QVERIFY(isValid);
    }

    void anUpdateTheKeyDidntSignIsRefused() {
        // Arrange
        const TestKey key;
        const TestKey otherKey;
        const QByteArray update = "an AppImage";

        // Act, Assert
        QVERIFY(!UpdateSignature::isValid(update, otherKey.sign(update), key.publicKey));
        QVERIFY(!UpdateSignature::isValid("a changed AppImage", key.sign(update), key.publicKey));
        QVERIFY(!UpdateSignature::isValid(update, QStringLiteral("c2ln"), key.publicKey));
        QVERIFY(!UpdateSignature::isValid(update, key.sign(update), QString()));
    }

    void aSignedFileIsCheckedWhole() {
        // Arrange
        const TestKey key;
        const QTemporaryDir folder;
        const QString path = folder.filePath(QStringLiteral("Trestle.AppImage"));
        const QByteArray update(qsizetype{1024} * 1024, 'x');
        write(path, update);

        // Act, Assert
        QVERIFY(UpdateSignature::fileIsValid(path, key.sign(update), key.publicKey));
        QVERIFY(!UpdateSignature::fileIsValid(path, key.sign(update.left(update.size() - 1)), key.publicKey));
    }

    void theRunnersFilesReplaceTheLastingCopy() {
        // Arrange
        const QTemporaryDir folder;
        const QString source = folder.filePath(QStringLiteral("AppImage/usr/lib/trestle"));
        const QString destination = folder.filePath(QStringLiteral("share/trestle/runner"));
        write(source + QStringLiteral("/trestle"), "new", true);
        write(source + QStringLiteral("/lines/claude/manifest.json"), "new");
        write(destination + QStringLiteral("/trestle"), "old", true);
        write(destination + QStringLiteral("/lines/claude/manifest.json"), "old");
        write(destination + QStringLiteral("/lines/claude/removed"), "old");

        // Act
        const std::optional<QString> failure = RunnerFiles::copy(source, destination);

        // Assert
        QVERIFY(!failure.has_value());
        QCOMPARE(read(destination + QStringLiteral("/trestle")), QByteArray("new"));
        QVERIFY(QFileInfo(destination + QStringLiteral("/trestle")).isExecutable());
        QCOMPARE(read(destination + QStringLiteral("/lines/claude/manifest.json")), QByteArray("new"));
        QVERIFY(!QFile::exists(destination + QStringLiteral("/lines/claude/removed")));
        QCOMPARE(QDir(destination).entryList(QDir::AllEntries | QDir::NoDotAndDotDot | QDir::Hidden).size(), 2);
    }

    void aLinkInTheRunnersFilesIsRefused() {
        // Arrange
        const QTemporaryDir folder;
        const QString source = folder.filePath(QStringLiteral("from"));
        const QString destination = folder.filePath(QStringLiteral("to"));
        write(source + QStringLiteral("/trestle"), "new", true);
        QDir().mkpath(source + QStringLiteral("/lines"));
        QFile::link(QDir::homePath(), source + QStringLiteral("/lines/claude"));
        write(destination + QStringLiteral("/trestle"), "old", true);

        // Act
        const std::optional<QString> failure = RunnerFiles::copy(source, destination);

        // Assert
        QVERIFY(failure.has_value());
        QCOMPARE(read(destination + QStringLiteral("/trestle")), QByteArray("old"));
    }
};

QTEST_MAIN(UpdatesTests)
#include "UpdatesTests.moc"
