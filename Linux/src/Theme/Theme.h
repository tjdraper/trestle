#pragma once

#include "Theme/HyprlandRounding.h"
#include "Theme/OmarchyThemeWatcher.h"
#include "Theme/PortalAppearance.h"
#include "Theme/ThemePalette.h"

#include <QColor>
#include <QObject>
#include <QVariantMap>
#include <QtQmlIntegration>

#include <memory>

// The app's colors and corners, followed live. On Omarchy they come from the current
// theme; elsewhere light or dark and the accent come from the desktop portal, and
// otherwise from the toolkit. ThemePalette says which Mac color each role stands for.
class Theme : public QObject {
    Q_OBJECT
    QML_ELEMENT
    QML_SINGLETON

    Q_PROPERTY(bool dark READ dark NOTIFY changed)
    Q_PROPERTY(QColor window READ window NOTIFY changed)
    Q_PROPERTY(QColor content READ content NOTIFY changed)
    Q_PROPERTY(QColor text READ text NOTIFY changed)
    Q_PROPERTY(QColor secondaryText READ secondaryText NOTIFY changed)
    Q_PROPERTY(QColor tertiaryText READ tertiaryText NOTIFY changed)
    Q_PROPERTY(QColor separator READ separator NOTIFY changed)
    Q_PROPERTY(QColor selection READ selection NOTIFY changed)
    Q_PROPERTY(QColor fill READ fill NOTIFY changed)
    Q_PROPERTY(QColor accent READ accent NOTIFY changed)
    Q_PROPERTY(QColor accentText READ accentText NOTIFY changed)
    Q_PROPERTY(QColor red READ red NOTIFY changed)
    Q_PROPERTY(QColor green READ green NOTIFY changed)
    Q_PROPERTY(QColor yellow READ yellow NOTIFY changed)
    Q_PROPERTY(QColor orange READ orange NOTIFY changed)
    Q_PROPERTY(QColor blue READ blue NOTIFY changed)
    Q_PROPERTY(QColor purple READ purple NOTIFY changed)
    // Every role by name, for what draws with them outside QML.
    Q_PROPERTY(QVariantMap roles READ roles NOTIFY changed)
    Q_PROPERTY(int radius READ radius NOTIFY changed)

public:
    enum class Desktop { Detect, ToolkitOnly };

    explicit Theme(QObject* parent = nullptr);
    // Tests pass their own Omarchy folder and leave the portal and Hyprland out.
    Theme(const QString& omarchyDirectory, Desktop desktop, QObject* parent = nullptr);

    [[nodiscard]] const ThemePalette& palette() const { return m_palette; }
    [[nodiscard]] bool dark() const { return m_palette.dark; }
    [[nodiscard]] QColor window() const { return m_palette.window; }
    [[nodiscard]] QColor content() const { return m_palette.content; }
    [[nodiscard]] QColor text() const { return m_palette.text; }
    [[nodiscard]] QColor secondaryText() const { return m_palette.secondaryText; }
    [[nodiscard]] QColor tertiaryText() const { return m_palette.tertiaryText; }
    [[nodiscard]] QColor separator() const { return m_palette.separator; }
    [[nodiscard]] QColor selection() const { return m_palette.selection; }
    [[nodiscard]] QColor fill() const { return m_palette.fill; }
    [[nodiscard]] QColor accent() const { return m_palette.accent; }
    [[nodiscard]] QColor accentText() const { return m_palette.accentText(); }
    [[nodiscard]] QColor red() const { return m_palette.red; }
    [[nodiscard]] QColor green() const { return m_palette.green; }
    [[nodiscard]] QColor yellow() const { return m_palette.yellow; }
    [[nodiscard]] QColor orange() const { return m_palette.orange; }
    [[nodiscard]] QColor blue() const { return m_palette.blue; }
    [[nodiscard]] QColor purple() const { return m_palette.purple; }
    [[nodiscard]] QVariantMap roles() const;
    [[nodiscard]] int radius() const { return m_rounding ? m_rounding->radius() : 0; }

signals:
    void changed();

private:
    void update();
    void applyToApplication() const;

    OmarchyThemeWatcher m_omarchy;
    std::unique_ptr<PortalAppearance> m_portal;
    std::unique_ptr<HyprlandRounding> m_rounding;
    ThemePalette m_palette;
};
