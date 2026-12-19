#pragma once

#include <QLocalSocket>
#include <QObject>
#include <QProcess>
#include <QString>

// Hyprland's window rounding, so the app's corners match its windows. Themes and the
// user's own config can both set it, so it's asked of hyprctl rather than read from a
// file, and asked again whenever Hyprland reloads its config.
class HyprlandRounding : public QObject {
    Q_OBJECT

public:
    explicit HyprlandRounding(QObject* parent = nullptr);

    // 0 outside Hyprland.
    [[nodiscard]] int radius() const { return m_radius; }
    void refresh();

signals:
    void changed();

private:
    void finished();

    QString m_hyprctl;
    QProcess m_query;
    QLocalSocket m_events;
    int m_radius = 0;
};
