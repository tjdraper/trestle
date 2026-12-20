#include "Session/Transcript/WholePixels.h"

#include <QQuickWindow>
#include <QtTest>

class WholePixelsTests : public QObject {
    Q_OBJECT

private slots:
    void aRectangleShrinksToThePixelsInsideIt_data() {
        QTest::addColumn<QRectF>("rect");
        QTest::addColumn<qreal>("scale");
        QTest::addColumn<QRectF>("pixels");
        QTest::newRow("already whole") << QRectF(0, 64, 900, 256) << 1.5 << QRectF(0, 96, 1350, 384);
        QTest::newRow("ends halfway through one") << QRectF(0, 64, 900, 255) << 1.5 << QRectF(0, 96, 1350, 382);
        QTest::newRow("starts halfway through one") << QRectF(0, 63, 901, 256) << 1.5 << QRectF(0, 95, 1351, 383);
        QTest::newRow("unscaled") << QRectF(0, 63, 901, 255) << 1.0 << QRectF(0, 63, 901, 255);
        QTest::newRow("smaller than one") << QRectF(0.4, 0.4, 0.2, 0.2) << 1.0 << QRectF(1, 1, 0, 0);
    }

    void aRectangleShrinksToThePixelsInsideIt() {
        // Arrange
        QFETCH(QRectF, rect);
        QFETCH(qreal, scale);
        QFETCH(QRectF, pixels);

        // Act
        const QRectF area = WholePixels::inside(rect, scale);

        // Assert
        QCOMPARE(QRectF(area.x() * scale, area.y() * scale, area.width() * scale, area.height() * scale), pixels);
        QCOMPARE(WholePixels::inside(area, scale), area);
    }

    void itFollowsWhatItsIn() {
        // Arrange
        QQuickWindow window;
        window.resize(200, 200);
        QQuickItem parent(window.contentItem());
        // Placed once it exists, as QML does.
        WholePixels item;
        item.setParentItem(&parent);
        item.setSize({100, 50});
        window.show();
        QVERIFY(QTest::qWaitForWindowExposed(&window));
        QCOMPARE(item.area().y(), 0);

        // Act
        parent.setY(10.25);
        window.update();

        // Assert
        QTRY_COMPARE(item.area(), QRectF(0, 0.75, 100, 49));
    }
};

QTEST_MAIN(WholePixelsTests)
#include "WholePixelsTests.moc"
