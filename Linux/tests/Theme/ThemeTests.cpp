#include "Theme/Theme.h"
#include "Theme/ThemePalette.h"

#include <QGuiApplication>
#include <QStyleHints>
#include <QTemporaryDir>
#include <QtTest>

namespace {

void write(const QString& path, const QByteArray& contents) {
    QVERIFY(QDir().mkpath(QFileInfo(path).absolutePath()));
    QFile file(path);
    QVERIFY(file.open(QIODevice::WriteOnly));
    QCOMPARE(file.write(contents), contents.size());
}

// What omarchy-theme-set does: stage the new theme beside the current one, delete the
// current one, and rename the new one into its place.
void switchTheme(const QString& currentDirectory, const QByteArray& colors) {
    const QString next = currentDirectory + QStringLiteral("/next-theme");
    write(next + QStringLiteral("/colors.toml"), colors);
    QVERIFY(QDir(currentDirectory + QStringLiteral("/theme")).removeRecursively());
    QVERIFY(QDir().rename(next, currentDirectory + QStringLiteral("/theme")));
}

const QByteArray roseDawn = R"(mode = "light"
accent = "#56949f"
selection = "#dfdad9"
background = "#faf4ed"
dark_background = "#ede7e1"
lighter_background = "#f2e9e1"
foreground = "#575279"
dark_foreground = "#9893a5"
light_foreground = "#6e6a86"
red = "#b4637a"
magenta = "#907aa9"
)";

const QByteArray tokyoNight = R"(mode = "dark"
accent = "#7aa2f7"
background = "#1a1b26"
foreground = "#a9b1d6"
)";

} // namespace

class ThemeTests : public QObject {
    Q_OBJECT

private slots:
    void anOmarchyThemeGivesEachRoleItsColor() {
        // Act
        const ThemePalette palette = ThemePalette::fromOmarchyColors(QString::fromUtf8(roseDawn));

        // Assert
        QVERIFY(!palette.dark);
        QCOMPARE(palette.content, QColor(0xfa, 0xf4, 0xed));
        QCOMPARE(palette.window, QColor(0xed, 0xe7, 0xe1));
        QCOMPARE(palette.text, QColor(0x57, 0x52, 0x79));
        QCOMPARE(palette.secondaryText, QColor(0x6e, 0x6a, 0x86));
        QCOMPARE(palette.tertiaryText, QColor(0x98, 0x93, 0xa5));
        QCOMPARE(palette.separator, QColor(0xdf, 0xda, 0xd9));
        QCOMPARE(palette.fill, QColor(0xf2, 0xe9, 0xe1));
        QCOMPARE(palette.accent, QColor(0x56, 0x94, 0x9f));
        QCOMPARE(palette.red, QColor(0xb4, 0x63, 0x7a));
        QCOMPARE(palette.purple, QColor(0x90, 0x7a, 0xa9));
    }

    void colorsAThemeLeavesOutComeFromTheNeutralPaletteOfItsMode() {
        // Act
        const ThemePalette palette = ThemePalette::fromOmarchyColors(QString::fromUtf8(tokyoNight));

        // Assert
        QVERIFY(palette.dark);
        QCOMPARE(palette.content, QColor(0x1a, 0x1b, 0x26));
        QCOMPARE(palette.window, ThemePalette::neutral(true).window);
        QCOMPARE(palette.separator, ThemePalette::neutral(true).separator);
    }

    void aThemeWithoutAModeIsDarkWhenItsBackgroundIs() {
        // Act
        const ThemePalette dark = ThemePalette::fromOmarchyColors(QStringLiteral("background = '#202020'\n"));
        const ThemePalette light = ThemePalette::fromOmarchyColors(QStringLiteral("background = '#e0e0e0'\n"));

        // Assert
        QVERIFY(dark.dark);
        QVERIFY(!light.dark);
    }

    void textOnTheAccentIsWhicheverOfBlackAndWhiteReads() {
        // Arrange
        ThemePalette palette = ThemePalette::neutral(false);

        // Act
        palette.accent = QColor(0x7a, 0xa2, 0xf7);
        const QColor onLightAccent = palette.accentText();
        palette.accent = QColor(0x20, 0x5e, 0xa6);
        const QColor onDarkAccent = palette.accentText();

        // Assert
        QCOMPARE(onLightAccent, QColor(Qt::black));
        QCOMPARE(onDarkAccent, QColor(Qt::white));
    }

    void withoutOmarchyTheThemeIsTheToolkitsLightOrDark() {
        // Arrange
        const QTemporaryDir directory;
        const bool toolkitDark = QGuiApplication::styleHints()->colorScheme() == Qt::ColorScheme::Dark;

        // Act
        const Theme theme(directory.filePath(QStringLiteral("omarchy/current")), Theme::Desktop::ToolkitOnly);

        // Assert
        QCOMPARE(theme.palette(), ThemePalette::neutral(toolkitDark));
    }

    void theThemeFollowsOmarchyThemeSwitches() {
        // Arrange
        const QTemporaryDir directory;
        const QString current = directory.filePath(QStringLiteral("current"));
        write(current + QStringLiteral("/theme/colors.toml"), roseDawn);
        const Theme theme(current, Theme::Desktop::ToolkitOnly);
        QCOMPARE(theme.accent(), QColor(0x56, 0x94, 0x9f));
        QSignalSpy changed(&theme, &Theme::changed);

        // Act and assert: the second switch shows the watch was re-armed after the first.
        switchTheme(current, tokyoNight);
        QTRY_COMPARE(theme.accent(), QColor(0x7a, 0xa2, 0xf7));
        QVERIFY(theme.dark());
        switchTheme(current, roseDawn);
        QTRY_COMPARE(theme.accent(), QColor(0x56, 0x94, 0x9f));
        QVERIFY(!theme.dark());
        QCOMPARE(changed.count(), 2);
    }

    void theThemeFallsBackWhenOmarchyGoesAndFollowsItWhenItComes() {
        // Arrange
        const QTemporaryDir directory;
        const QString current = directory.filePath(QStringLiteral("state/omarchy/current"));
        const Theme theme(current, Theme::Desktop::ToolkitOnly);
        const ThemePalette fallback = theme.palette();

        // Act and assert
        write(current + QStringLiteral("/theme/colors.toml"), tokyoNight);
        QTRY_COMPARE(theme.accent(), QColor(0x7a, 0xa2, 0xf7));
        QVERIFY(QDir(current + QStringLiteral("/theme")).removeRecursively());
        QTRY_COMPARE(theme.palette(), fallback);
    }
};

QTEST_MAIN(ThemeTests)
#include "ThemeTests.moc"
