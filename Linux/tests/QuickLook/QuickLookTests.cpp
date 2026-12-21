#include "QuickLook/QuickLook.h"

#include <QBuffer>
#include <QClipboard>
#include <QGuiApplication>
#include <QImage>
#include <QMimeData>
#include <QSignalSpy>
#include <QTemporaryDir>
#include <QtTest>

namespace {

QByteArray png() {
    QByteArray bytes;
    QBuffer buffer(&bytes);
    buffer.open(QIODevice::WriteOnly);
    QImage image(4, 3, QImage::Format_RGB32);
    image.fill(Qt::red);
    image.save(&buffer, "PNG");
    return bytes;
}

} // namespace

class QuickLookTests : public QObject {
    Q_OBJECT

private slots:
    void anImageIsKnownByItsBytesNotItsName() {
        // Arrange
        const QTemporaryDir folder;
        FileDownloads downloads(folder.path());
        QuickLook quickLook(downloads);
        const QSignalSpy shown(&quickLook, &QuickLook::requested);

        // Act
        const bool showsText = quickLook.show("<svg xmlns=\"http://www.w3.org/2000/svg\"/>", QStringLiteral("drawing.png"));
        const bool showsImage = quickLook.show(png(), QStringLiteral("notes.txt"));

        // Assert
        QVERIFY(!showsText);
        QVERIFY(showsImage);
        QCOMPARE(shown.size(), 1);
        QCOMPARE(quickLook.mimeType(), QStringLiteral("image/png"));
        QCOMPARE(quickLook.name(), QStringLiteral("notes.png"));
    }

    void anImageOverTheLimitIsRefused() {
        // Arrange
        const QTemporaryDir folder;
        FileDownloads downloads(folder.path());
        QuickLook quickLook(downloads);
        QByteArray large = png();
        large.resize(QuickLook::limit + 1);

        // Act
        const bool isShown = quickLook.show(large, QStringLiteral("large.png"));

        // Assert
        QVERIFY(!isShown);
    }

    void theTranscriptsImageGetsANameWithItsType() {
        // Arrange
        const QTemporaryDir folder;
        FileDownloads downloads(folder.path());
        QuickLook quickLook(downloads);

        // Act
        QVERIFY(quickLook.show(png(), QStringLiteral("Image")));

        // Assert
        QCOMPARE(quickLook.name(), QStringLiteral("Image.png"));
        QVERIFY(quickLook.showScript().startsWith(QStringLiteral("quickLook.receive({")));
        QVERIFY(quickLook.showScript().contains(QString::fromLatin1(png().toBase64())));
    }

    void copyingPutsTheBytesOnTheClipboardUnderTheirType() {
        // Arrange
        const QTemporaryDir folder;
        FileDownloads downloads(folder.path());
        QuickLook quickLook(downloads);
        QVERIFY(quickLook.show(png(), QStringLiteral("shot.png")));

        // Act
        quickLook.copy();

        // Assert
        QCOMPARE(QGuiApplication::clipboard()->mimeData()->data(QStringLiteral("image/png")), png());
    }

    void aMissingFileSaysSo() {
        // Arrange
        const QTemporaryDir folder;
        FileDownloads downloads(folder.path());
        QuickLook quickLook(downloads);

        // Act
        const std::optional<QString> failure = quickLook.showFile(folder.filePath(QStringLiteral("missing.png")));

        // Assert
        QVERIFY(failure.has_value());
    }
};

QTEST_MAIN(QuickLookTests)
#include "QuickLookTests.moc"
