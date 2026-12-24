#include "Session/Transcript/PagePictureKeeper.h"

#include <QSignalSpy>
#include <QtTest>

namespace {

// Says its scene graph is stopping whenever it's out of sight, as a window does with the threaded
// render loop, which the offscreen platform doesn't use.
class StoppingWindow : public QQuickWindow {
    Q_OBJECT

public:
    bool shown = true;

    // Returns how many times it said so.
    int goOutOfSight() {
        setVisible(shown);
        const QSignalSpy stops(this, &QQuickWindow::sceneGraphAboutToStop);
        QEvent event(QEvent::Expose);
        QCoreApplication::sendEvent(this, &event);
        return static_cast<int>(stops.count());
    }

protected:
    bool event(QEvent* event) override {
        if (event->type() == QEvent::Expose) {
            emit sceneGraphAboutToStop();
            return true;
        }
        return QQuickWindow::event(event);
    }
};

} // namespace

class PagePictureKeeperTests : public QObject {
    Q_OBJECT

private slots:
    void aCoveredWindowKeepsThePicture() {
        // Arrange
        StoppingWindow watched;
        StoppingWindow other;
        QQuickItem view(watched.contentItem());
        PagePictureKeeper keeper;
        keeper.setView(&view);

        // Act
        const int stops = watched.goOutOfSight();
        const int otherStops = other.goOutOfSight();

        // Assert
        QVERIFY(!watched.isExposed());
        QCOMPARE(stops, 0);
        QCOMPARE(otherStops, 1);
    }

    void aClosedWindowFreesIt() {
        // Arrange
        StoppingWindow window;
        window.shown = false;
        QQuickItem view(window.contentItem());
        PagePictureKeeper keeper;
        keeper.setView(&view);

        // Act
        const int stops = window.goOutOfSight();

        // Assert
        QCOMPARE(stops, 1);
    }

    void itFollowsThePageToAnotherWindow() {
        // Arrange
        StoppingWindow first;
        StoppingWindow second;
        QQuickItem view(first.contentItem());
        PagePictureKeeper keeper;
        keeper.setView(&view);

        // Act
        view.setParentItem(second.contentItem());

        // Assert
        QCOMPARE(first.goOutOfSight(), 1);
        QCOMPARE(second.goOutOfSight(), 0);
    }
};

QTEST_MAIN(PagePictureKeeperTests)
#include "PagePictureKeeperTests.moc"
