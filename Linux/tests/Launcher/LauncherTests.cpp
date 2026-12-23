#include "Launcher/DesktopEntry.h"
#include "Launcher/LauncherEntry.h"

#include <QDir>
#include <QFile>
#include <QFileInfo>
#include <QSettings>
#include <QTemporaryDir>
#include <QtTest>

namespace {

const QByteArray carriedEntry = "[Desktop Entry]\nType=Application\nName=Trestle\nExec=trestle-app\nIcon=trestle\n";
const QByteArray carriedQuickLook = "[Desktop Entry]\nType=Application\nName=Trestle Quick Look\nExec=trestle-app\nNoDisplay=true\n";

// An AppImage with its entries and icons, a user's data folder, and a system's, all temporary.
struct Computer {
    Computer() : settings(folder.filePath(QStringLiteral("settings.ini")), QSettings::IniFormat) {
        write(QStringLiteral("carried/applications/trestle.desktop"), carriedEntry);
        write(QStringLiteral("carried/applications/trestle-quick-look.desktop"), carriedQuickLook);
        write(QStringLiteral("carried/icons/hicolor/scalable/apps/trestle.svg"), "<svg/>");
        write(QStringLiteral("carried/icons/hicolor/48x48/apps/trestle.png"), "png");
        write(QStringLiteral("Downloads/Trestle.AppImage"), "app");
    }

    [[nodiscard]] QString path(const QString& name) const { return folder.filePath(name); }
    void write(const QString& name, const QByteArray& bytes) const {
        QDir().mkpath(QFileInfo(path(name)).absolutePath());
        QFile file(path(name));
        QVERIFY(file.open(QIODevice::WriteOnly));
        file.write(bytes);
    }
    [[nodiscard]] QByteArray read(const QString& name) const {
        QFile file(path(name));
        return file.open(QIODevice::ReadOnly) ? file.readAll() : QByteArray();
    }
    [[nodiscard]] QString appEntryNames() const {
        return DesktopEntry::appImage(read(QStringLiteral("user/applications/trestle.desktop"))).value_or(QString());
    }
    [[nodiscard]] LauncherEntry::Places places(const QString& appImage) const {
        return {.appImage = path(appImage),
                .carried = path(QStringLiteral("carried")),
                .userData = path(QStringLiteral("user")),
                .systemData = {path(QStringLiteral("system"))}};
    }

    QTemporaryDir folder;
    QSettings settings;
};

const QString downloaded = QStringLiteral("Downloads/Trestle.AppImage");
const QString moved = QStringLiteral("Applications/Trestle.AppImage");
const QString userEntry = QStringLiteral("user/applications/trestle.desktop");
const QString userQuickLook = QStringLiteral("user/applications/trestle-quick-look.desktop");
const QString userIcon = QStringLiteral("user/icons/hicolor/48x48/apps/trestle.png");
const QString userDrawing = QStringLiteral("user/icons/hicolor/scalable/apps/trestle.svg");

} // namespace

class LauncherTests : public QObject {
    Q_OBJECT

private slots:
    void anEntryKeepsEverythingButItsCommand() {
        const QByteArray entry = DesktopEntry::forAppImage(carriedEntry, QStringLiteral("/home/me/Trestle.AppImage"));
        QCOMPARE(entry, QByteArray("[Desktop Entry]\nType=Application\nName=Trestle\nExec=/home/me/Trestle.AppImage\nIcon=trestle\n"
                                   "X-Trestle-AppImage=/home/me/Trestle.AppImage\n"));
    }

    void aPathIsQuotedAsTheSpecificationAsks_data() {
        QTest::addColumn<QString>("path");
        QTest::addColumn<QString>("command");
        QTest::newRow("space") << QStringLiteral("/a b/T") << QStringLiteral(R"("/a b/T")");
        QTest::newRow("percent") << QStringLiteral("/a%f/T") << QStringLiteral("/a%%f/T");
        QTest::newRow("dollar") << QStringLiteral("/a$b/T") << QStringLiteral(R"("/a\\$b/T")");
        QTest::newRow("quote") << QStringLiteral("/a\"b/T") << QStringLiteral(R"("/a\\"b/T")");
        QTest::newRow("backslash") << QStringLiteral("/a\\b/T") << QStringLiteral(R"("/a\\\\b/T")");
        QTest::newRow("newline") << QStringLiteral("/a\nExec=b/T") << QStringLiteral(R"("/a\nExec=b/T")");
        QTest::newRow("accent") << QStringLiteral("/é/T") << QStringLiteral("/é/T");
    }

    void aPathIsQuotedAsTheSpecificationAsks() {
        QFETCH(const QString, path);
        QFETCH(const QString, command);
        const QByteArray entry = DesktopEntry::forAppImage(carriedEntry, path);
        QCOMPARE(QString::fromUtf8(entry.split('\n').at(3)), QStringLiteral("Exec=") + command);
        QCOMPARE(DesktopEntry::appImage(entry), path);
    }

    void addingWritesTheEntriesAndIconsAndRemovingTakesThemOut() {
        // Arrange
        const Computer computer;
        QSettings settings(computer.path(QStringLiteral("settings.ini")), QSettings::IniFormat);
        LauncherEntry launcher(computer.places(downloaded), settings);
        const bool wasOffered = launcher.isOffered();

        // Act
        const bool isAdded = launcher.add();

        // Assert
        QVERIFY(wasOffered);
        QVERIFY(isAdded && launcher.isAdded() && !launcher.isOffered());
        QCOMPARE(computer.appEntryNames(), computer.path(downloaded));
        QVERIFY(computer.read(userQuickLook).contains("NoDisplay=true"));
        QCOMPARE(computer.read(userIcon), QByteArray("png"));
        QCOMPARE(computer.read(userDrawing), QByteArray("<svg/>"));

        // Act
        const bool isRemoved = launcher.remove();

        // Assert
        QVERIFY(isRemoved && launcher.canAdd() && !launcher.isOffered());
        for (const QString& name : {userEntry, userQuickLook, userIcon, userDrawing}) {
            QVERIFY2(!QFileInfo::exists(computer.path(name)), qPrintable(name));
        }
    }

    void theOfferIsMadeOnce() {
        // Arrange
        Computer computer;
        LauncherEntry launcher(computer.places(downloaded), computer.settings);

        // Act
        launcher.decline();

        // Assert
        QVERIFY(!launcher.isOffered());
        QVERIFY(launcher.canAdd());
        const LauncherEntry nextLaunch(computer.places(downloaded), computer.settings);
        QVERIFY(!nextLaunch.isOffered());
    }

    void nothingIsOfferedToACopyThatIsntAnAppImage() {
        Computer computer;
        LauncherEntry::Places places = computer.places(downloaded);
        places.appImage.clear();
        const LauncherEntry launcher(places, computer.settings);
        QVERIFY(!launcher.canAdd() && !launcher.isAdded() && !launcher.isOffered());
    }

    void anEntryFromAnythingElseIsLeftAlone() {
        for (const QString& name : {userEntry, QStringLiteral("system/applications/trestle.desktop")}) {
            // Arrange
            Computer computer;
            computer.write(name, carriedEntry);
            LauncherEntry launcher(computer.places(downloaded), computer.settings);

            // Act
            const bool isOffered = launcher.isOffered();
            launcher.keepCurrent();
            const bool isAdded = launcher.add();

            // Assert
            QVERIFY(!isOffered && !isAdded && !launcher.isAdded());
            QVERIFY(!launcher.failure().isEmpty());
            QCOMPARE(computer.read(name), carriedEntry);
        }
    }

    void aQuickLookEntryFromAnythingElseIsLeftAlone() {
        // Arrange
        Computer computer;
        computer.write(userQuickLook, carriedQuickLook);
        LauncherEntry launcher(computer.places(downloaded), computer.settings);

        // Act
        const bool isAdded = launcher.add();
        const QByteArray afterAdding = computer.read(userQuickLook);
        const bool isRemoved = launcher.remove();

        // Assert
        QVERIFY(isAdded && isRemoved);
        QCOMPARE(afterAdding, carriedQuickLook);
        QCOMPARE(computer.read(userQuickLook), carriedQuickLook);
    }

    void anEntryThatReplacedItsOwnKeepsItsIcons() {
        // Arrange
        Computer computer;
        LauncherEntry launcher(computer.places(downloaded), computer.settings);
        QVERIFY(launcher.add());
        computer.write(userEntry, carriedEntry);

        // Act
        launcher.remove();

        // Assert
        QCOMPARE(computer.read(userEntry), carriedEntry);
        QCOMPARE(computer.read(userIcon), QByteArray("png"));
        QVERIFY(!launcher.isAdded() && !launcher.canAdd());
    }

    void anAppImageThatMovedTakesItsEntryAlong() {
        // Arrange
        Computer computer;
        QVERIFY(LauncherEntry(computer.places(downloaded), computer.settings).add());
        QDir().mkpath(computer.path(QStringLiteral("Applications")));
        QVERIFY(QFile::rename(computer.path(downloaded), computer.path(moved)));

        // Act
        LauncherEntry launcher(computer.places(moved), computer.settings);
        launcher.keepCurrent();

        // Assert
        QCOMPARE(computer.appEntryNames(), computer.path(moved));
        QCOMPARE(DesktopEntry::appImage(computer.read(userQuickLook)), computer.path(moved));
    }

    void aSecondAppImageDoesntTakeTheEntryOfOneStillThere() {
        // Arrange
        Computer computer;
        QVERIFY(LauncherEntry(computer.places(downloaded), computer.settings).add());
        computer.write(moved, "app");

        // Act
        LauncherEntry second(computer.places(moved), computer.settings);
        second.keepCurrent();

        // Assert
        QCOMPARE(computer.appEntryNames(), computer.path(downloaded));
    }

    void anUpdateBringsItsOwnEntryAndIcons() {
        // Arrange
        Computer computer;
        LauncherEntry launcher(computer.places(downloaded), computer.settings);
        QVERIFY(launcher.add());
        computer.write(QStringLiteral("carried/applications/trestle.desktop"), carriedEntry + "Comment=New\n");
        computer.write(QStringLiteral("carried/icons/hicolor/48x48/apps/trestle.png"), "new png");

        // Act
        launcher.keepCurrent();

        // Assert
        QVERIFY(computer.read(userEntry).contains("Comment=New"));
        QCOMPARE(computer.read(userIcon), QByteArray("new png"));
    }

    void aFolderThatCantBeWrittenSaysSoAndKeepsTheOffer() {
        // Arrange
        Computer computer;
        // A file where the folder would go, which stops even root.
        computer.write(QStringLiteral("user/applications"), "");
        LauncherEntry launcher(computer.places(downloaded), computer.settings);

        // Act
        const bool isAdded = launcher.add();

        // Assert
        QVERIFY(!isAdded);
        QVERIFY(launcher.failure().contains(computer.path(QStringLiteral("user"))));
        QVERIFY(launcher.isOffered());
        QVERIFY(!QFileInfo::exists(computer.path(userIcon)));
    }

    void anEntryRemovedByHandIsNoticed() {
        // Arrange
        Computer computer;
        LauncherEntry launcher(computer.places(downloaded), computer.settings);
        QVERIFY(launcher.add());
        const QSignalSpy changed(&launcher, &LauncherEntry::changed);

        // Act
        QVERIFY(QFile::remove(computer.path(userEntry)));
        launcher.refresh();

        // Assert
        QVERIFY(launcher.canAdd());
        QCOMPARE(changed.size(), 1);
    }
};

QTEST_GUILESS_MAIN(LauncherTests)
#include "LauncherTests.moc"
