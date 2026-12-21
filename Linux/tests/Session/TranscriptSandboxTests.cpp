#include "Session/Transcript/TranscriptSandbox.h"

#include <QDir>
#include <QFile>
#include <QSignalSpy>
#include <QTemporaryDir>
#include <QtTest>

namespace {

// A folder laid out as /proc is, where each process's user namespace is a link to its name.
void process(const QTemporaryDir& proc, const QString& name, const QString& userNamespace) {
    QDir(proc.path()).mkpath(name + QStringLiteral("/ns"));
    QFile::link(userNamespace, proc.filePath(name + QStringLiteral("/ns/user")));
}

const QString appNamespace = QStringLiteral("user:[4026531837]");

} // namespace

class TranscriptSandboxTests : public QObject {
    Q_OBJECT

private slots:
    void aPageInTheAppsOwnUserNamespaceRunsUnderPartOfItsSandbox() {
        // Arrange
        const QTemporaryDir proc;
        process(proc, QStringLiteral("self"), appNamespace);
        process(proc, QStringLiteral("41"), QStringLiteral("user:[4026532289]"));
        process(proc, QStringLiteral("42"), appNamespace);
        TranscriptSandbox sandbox(proc.path(), {}, QStringLiteral("/usr/bin/trestle-app"));
        const QSignalSpy changed(&sandbox, &TranscriptSandbox::changed);

        // Act
        sandbox.check(41);
        const bool afterWhole = sandbox.isPartial();
        sandbox.check(42);
        sandbox.check(41);

        // Assert
        QVERIFY(!afterWhole);
        QVERIFY(sandbox.isPartial());
        QCOMPARE(changed.count(), 1);
    }

    void aPageWhoseNamespaceCantBeReadRaisesNothing() {
        // Arrange
        const QTemporaryDir proc;
        process(proc, QStringLiteral("self"), appNamespace);
        TranscriptSandbox sandbox(proc.path(), {}, QStringLiteral("/usr/bin/trestle-app"));

        // Act
        sandbox.check(43);
        sandbox.check(0);

        // Assert
        QVERIFY(!sandbox.isPartial());
        QCOMPARE(TranscriptSandbox::hasOwnUserNamespace(proc.path(), 43), std::nullopt);
    }

    void anAppImagesProfileNamesEveryFolderItCouldRunFrom() {
        // Arrange
        const TranscriptSandbox appImage(QStringLiteral("/proc"), QStringLiteral("/tmp/.mount_TrestlpiGMMN"),
                                         QStringLiteral("/tmp/.mount_TrestlpiGMMN/usr/bin/trestle-app"));
        const TranscriptSandbox installed(QStringLiteral("/proc"), {}, QStringLiteral("/usr/bin/trestle-app"));

        // Act
        const QString appImageProfile = appImage.profile();
        const QString installedProfile = installed.profile();

        // Assert
        QVERIFY(appImage.isAppImage());
        QVERIFY(appImageProfile.contains(QStringLiteral("profile trestle \"/tmp/.mount_Trestl*/usr/bin/trestle-app\" flags=(unconfined) {")));
        QVERIFY(appImageProfile.contains(QStringLiteral("  userns,\n")));
        QVERIFY(installedProfile.contains(QStringLiteral("profile trestle \"/usr/bin/trestle-app\"")));
    }
};

QTEST_GUILESS_MAIN(TranscriptSandboxTests)
#include "TranscriptSandboxTests.moc"
