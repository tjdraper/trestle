#pragma once

#include <QColor>
#include <QDBusVariant>
#include <QObject>
#include <QString>
#include <QVariant>

#include <optional>

// Light or dark and the accent, from the desktop portal's appearance settings, which
// GNOME, KDE and most other desktops answer.
class PortalAppearance : public QObject {
    Q_OBJECT

public:
    explicit PortalAppearance(QObject* parent = nullptr);

    // Nothing when the desktop has no preference.
    [[nodiscard]] std::optional<bool> prefersDark() const { return m_prefersDark; }
    [[nodiscard]] std::optional<QColor> accent() const { return m_accent; }

signals:
    void changed();

private slots:
    void settingChanged(const QString& group, const QString& key, const QDBusVariant& value);

private:
    void read(const QString& key);
    void apply(const QString& key, const QVariant& wrapped);

    std::optional<bool> m_prefersDark;
    std::optional<QColor> m_accent;
};
