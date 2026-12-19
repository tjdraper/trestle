#include "Runners/ThisComputer/LocalRunnerService.h"

#include <QFile>
#include <QTemporaryDir>
#include <QtTest>

namespace {

// A stand-in for a program, so no test touches the user's systemd or runner.
QString script(const QTemporaryDir& folder, const QString& name, const QString& body) {
    const QString path = folder.filePath(name);
    QFile file(path);
    if (file.open(QIODevice::WriteOnly)) {
        file.write("#!/bin/sh\n" + body.toUtf8() + '\n');
        file.close();
        file.setPermissions(QFile::ReadOwner | QFile::WriteOwner | QFile::ExeOwner);
    }
    return path;
}

LocalRunnerService::State stateWhen(const QString& systemctlBody, bool hasCommand = true) {
    const QTemporaryDir folder;
    LocalRunnerService service({.systemctl = script(folder, QStringLiteral("systemctl"), systemctlBody),
                                .trestle = hasCommand ? script(folder, QStringLiteral("trestle"), QStringLiteral("exit 0")) : QString()});
    QCoro::waitFor(service.check());
    return service.state();
}

} // namespace

class LocalRunnerServiceTests : public QObject {
    Q_OBJECT

private slots:
    void theUnitsStateSaysWhetherTheRunnerRunsAtLogin() {
        using State = LocalRunnerService::State;
        QCOMPARE(stateWhen(QStringLiteral("printf 'ActiveState=active\\nUnitFileState=enabled\\n'")), State::On);
        QCOMPARE(stateWhen(QStringLiteral("printf 'ActiveState=failed\\nUnitFileState=enabled\\n'")), State::Stopped);
        QCOMPARE(stateWhen(QStringLiteral("printf 'ActiveState=inactive\\nUnitFileState=\\n'")), State::Off);
        QCOMPARE(stateWhen(QStringLiteral("printf 'ActiveState=inactive\\nUnitFileState=\\n'"), false), State::MissingCommand);
        QCOMPARE(stateWhen(QStringLiteral("printf 'ActiveState=active\\nUnitFileState=enabled\\n'"), false), State::On);
        QCOMPARE(stateWhen(QStringLiteral("echo 'Failed to connect to bus' >&2; exit 1")), State::NoSystemd);
    }

    void withoutSystemdNothingIsRun() {
        LocalRunnerService service({.systemctl = {}, .trestle = {}});
        QCoro::waitFor(service.check());
        QCOMPARE(service.state(), LocalRunnerService::State::NoSystemd);
    }

    void turningItOnInstallsTheRunnerAndSaysWhenItRuns() {
        // Arrange
        const QTemporaryDir folder;
        const QString mark = folder.filePath(QStringLiteral("installed"));
        LocalRunnerService service(
            {.systemctl = script(folder, QStringLiteral("systemctl"),
                                 QStringLiteral("test -e '%1' && printf 'ActiveState=active\\nUnitFileState=enabled\\n' || "
                                                "printf 'ActiveState=inactive\\nUnitFileState=\\n'")
                                     .arg(mark)),
             .trestle =
                 script(folder, QStringLiteral("trestle"), QStringLiteral("test \"$*\" = 'runner install' && touch '%1'").arg(mark))});
        QCoro::waitFor(service.check());
        const QSignalSpy installed(&service, &LocalRunnerService::installed);

        // Act
        service.install();

        // Assert
        QTRY_COMPARE(installed.count(), 1);
        QCOMPARE(service.state(), LocalRunnerService::State::On);
        QCOMPARE(service.failure(), QString());
    }

    void aFailedInstallSaysWhatTheCommandSaid() {
        // Arrange
        const QTemporaryDir folder;
        LocalRunnerService service(
            {.systemctl = script(folder, QStringLiteral("systemctl"), QStringLiteral("printf 'ActiveState=inactive\\n'")),
             .trestle = script(folder, QStringLiteral("trestle"), QStringLiteral("echo 'no lingering' >&2; exit 1"))});
        QCoro::waitFor(service.check());

        // Act
        service.install();

        // Assert
        QTRY_COMPARE(service.failure(), QStringLiteral("no lingering"));
        QVERIFY(!service.isInstalling());
        QCOMPARE(service.state(), LocalRunnerService::State::Off);
    }

    // Installing restarts the runner, which would end the turns it has under way.
    void aRunnerThatsRunningIsNeverInstalledOver() {
        // Arrange
        const QTemporaryDir folder;
        const QString mark = folder.filePath(QStringLiteral("installed"));
        LocalRunnerService service({.systemctl = script(folder, QStringLiteral("systemctl"),
                                                        QStringLiteral("printf 'ActiveState=active\\nUnitFileState=enabled\\n'")),
                                    .trestle = script(folder, QStringLiteral("trestle"), QStringLiteral("touch '%1'").arg(mark))});
        QCoro::waitFor(service.check());

        // Act
        service.install();
        QTest::qWait(100);

        // Assert
        QVERIFY(!QFile::exists(mark));
    }
};

QTEST_GUILESS_MAIN(LocalRunnerServiceTests)
#include "LocalRunnerServiceTests.moc"
