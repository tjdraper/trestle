#include "FirstRun/FirstRun.h"

#include <QTemporaryDir>
#include <QtTest>

class FirstRunTests : public QObject {
    Q_OBJECT

private slots:
    void itOpensUntilItsFinishedAndWheneverThereIsNoRunner() {
        // Arrange
        const QTemporaryDir folder;
        QSettings settings(folder.filePath(QStringLiteral("app.conf")), QSettings::IniFormat);
        FirstRun firstRun(settings);

        // Act, Assert
        QVERIFY(firstRun.opensAtLaunch(false, false));
        QVERIFY(firstRun.opensAtLaunch(false, true));
        firstRun.finish();
        QVERIFY(!firstRun.opensAtLaunch(false, true));
        QVERIFY(firstRun.opensAtLaunch(false, false));
    }

    void aComputerWhoseRunnerRunsHasNothingToSetUp() {
        // Arrange
        const QTemporaryDir folder;
        QSettings settings(folder.filePath(QStringLiteral("app.conf")), QSettings::IniFormat);
        FirstRun firstRun(settings);

        // Act, Assert
        QVERIFY(!firstRun.opensAtLaunch(true, false));
        // Turned off later, with a runner paired, it stays away.
        QVERIFY(!firstRun.opensAtLaunch(false, true));
    }
};

QTEST_GUILESS_MAIN(FirstRunTests)
#include "FirstRunTests.moc"
