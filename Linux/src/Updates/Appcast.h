#pragma once

#include <QByteArray>
#include <QList>
#include <QString>
#include <QUrl>

#include <optional>

// The AppImage's feed, docs/linux-appcast.xml, in Sparkle's format, as the Mac's is. Each item
// carries one enclosure per architecture, told apart by `sparkle:os` ("linux-x86_64",
// "linux-aarch64"), as WinSparkle tells its platforms apart.
struct Appcast {
    struct Item {
        QString version;
        QUrl download;
        qint64 length = 0;
        QString signature;
        // Markdown, or empty. The feed isn't signed, so `ReleaseNotes` shows them.
        QString notes;
    };

    // The items with an enclosure for `architecture`, which isn't checked against this computer
    // so tests can read either.
    [[nodiscard]] static QList<Item> parse(const QByteArray& xml, const QString& architecture);

    // Sparkle's comparison for the versions the release scripts make: numbers compared one by
    // one, and a version that runs on past an equal start is the newer.
    [[nodiscard]] static int compareVersions(const QString& left, const QString& right);

    // Whether both are versions the release scripts make, and `version` is the newer. A build from
    // source, such as one versioned by its git description, never is.
    [[nodiscard]] static bool isNewerRelease(const QString& version, const QString& than);

    // The newest item past `currentVersion`, if there is one.
    [[nodiscard]] static std::optional<Item> newest(const QList<Item>& items, const QString& currentVersion);

    [[nodiscard]] static QString thisArchitecture();
};
