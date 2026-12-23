#pragma once

#include <QObject>
#include <QSettings>
#include <QString>
#include <QStringList>
#include <QtQmlIntegration>

#include <optional>

// The entries and icons that put an AppImage in the desktop's launcher and dock. A package installs
// its own, but nothing does for a downloaded AppImage, so the app offers once to copy in the ones it
// carries, naming itself. Each entry it writes says which AppImage it's for, and it never changes or
// removes one that doesn't.
class LauncherEntry : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_UNCREATABLE("The app has one")

    Q_PROPERTY(bool canAdd READ canAdd NOTIFY changed)
    Q_PROPERTY(bool isAdded READ isAdded NOTIFY changed)
    // Why the last change to the launcher didn't happen, or empty.
    Q_PROPERTY(QString failure READ failure NOTIFY changed)

public:
    struct Places {
        // The running AppImage, or empty when this copy didn't start from one.
        QString appImage;
        // The `share` folder holding the entries and icons this copy carries.
        QString carried;
        // The user's own data folder, where they're added.
        QString userData;
        // Where else the desktop looks for entries, such as a package's.
        QStringList systemData;

        static Places find();
    };

    LauncherEntry(Places places, QSettings& settings, QObject* parent = nullptr);

    [[nodiscard]] bool canAdd() const { return m_state == State::Absent; }
    [[nodiscard]] bool isAdded() const { return m_state == State::Added; }
    // Whether the offer to add it hasn't been answered yet.
    [[nodiscard]] bool isOffered() const;
    [[nodiscard]] QString failure() const { return m_failure; }

    // Points an entry it wrote at this AppImage when the one it named is gone, and brings the entries
    // and icons up to this version's.
    void keepCurrent();
    // Looks again, since a person or a package can add or remove an entry meanwhile.
    Q_INVOKABLE void refresh();
    Q_INVOKABLE bool add();
    Q_INVOKABLE bool remove();
    // Not Now, after which only the Help menu offers it.
    void decline();

signals:
    void changed();

private:
    // Unavailable when this copy isn't an AppImage, or something else already added a Trestle.
    enum class State : quint8 { Unavailable, Absent, Added };

    [[nodiscard]] State look() const;
    [[nodiscard]] QString added(const QString& entry) const;
    [[nodiscard]] QStringList carriedIcons() const;
    [[nodiscard]] bool write() const;
    // Leaves one that something else wrote as it is.
    [[nodiscard]] bool writeEntry(const QString& entry) const;
    [[nodiscard]] bool erase() const;
    // Tells a cache of the icon theme that it's out of date, which it can't see from a file added to a
    // folder further down.
    void touchIconTheme() const;
    void settle(const QString& failure);

    Places m_places;
    QSettings& m_settings;
    State m_state = State::Unavailable;
    QString m_failure;
};
