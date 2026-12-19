#include "App/RunningCopy.h"

#include <QProcess>
#include <QSignalSpy>
#include <QTemporaryDir>
#include <QtTest>

class RunningCopyTests : public QObject {
    Q_OBJECT

private slots:
    void aLaterLaunchHandsItsTokenToTheRunningCopy() {
        // Arrange
        const QTemporaryDir directory;
        RunningCopy runningCopy(directory.path());
        QVERIFY(runningCopy.claim());
        QSignalSpy launched(&runningCopy, &RunningCopy::launched);
        QProcessEnvironment environment = QProcessEnvironment::systemEnvironment();
        environment.insert(QStringLiteral("XDG_ACTIVATION_TOKEN"), QStringLiteral("token-from-the-launcher"));
        environment.remove(QStringLiteral("DESKTOP_STARTUP_ID"));
        QProcess later;
        later.setProcessEnvironment(environment);

        // Act
        later.start(QStringLiteral(LAUNCHER), {directory.path()});

        // Assert
        QVERIFY(launched.wait());
        QVERIFY(later.waitForFinished());
        QCOMPARE(later.exitCode(), 0);
        QCOMPARE(launched.constFirst().constFirst().toString(), QStringLiteral("token-from-the-launcher"));
    }

    void theFirstLaunchBecomesTheRunningCopyOnceTheLastOneQuits() {
        // Arrange
        const QTemporaryDir directory;
        {
            RunningCopy quitting(directory.path());
            QVERIFY(quitting.claim());
        }
        QProcess later;

        // Act
        later.start(QStringLiteral(LAUNCHER), {directory.path()});

        // Assert
        QVERIFY(later.waitForFinished());
        QCOMPARE(later.exitCode(), 2);
    }

    void theRunningCopysFolderIsOnlyTheUsers() {
        // Arrange
        const QTemporaryDir parent;
        const QString directory = parent.filePath(QStringLiteral("trestle-app"));
        RunningCopy runningCopy(directory);

        // Act
        QVERIFY(runningCopy.claim());

        // Assert
        QCOMPARE(QFile::permissions(directory) & ~(QFile::ReadUser | QFile::WriteUser | QFile::ExeUser),
                 QFile::ReadOwner | QFile::WriteOwner | QFile::ExeOwner);
    }
};

QTEST_GUILESS_MAIN(RunningCopyTests)
#include "RunningCopyTests.moc"
