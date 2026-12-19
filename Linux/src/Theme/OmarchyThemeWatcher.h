#pragma once

#include <QFileSystemWatcher>
#include <QObject>
#include <QString>
#include <QTimer>

#include <optional>

// The current Omarchy theme's colors.toml, followed live.
class OmarchyThemeWatcher : public QObject {
    Q_OBJECT

public:
    // `currentDirectory` is Omarchy's `current` state folder, which holds `theme/`.
    explicit OmarchyThemeWatcher(QString currentDirectory, QObject* parent = nullptr);

    static QString defaultDirectory();

    // The file's text, or nothing when there's no Omarchy theme.
    [[nodiscard]] const std::optional<QString>& colors() const { return m_colors; }

signals:
    void changed();

private:
    void reload();

    QString m_directory;
    std::optional<QString> m_colors;
    QFileSystemWatcher m_watcher;
    QTimer m_debounce;
};
