#include "Theme/Theme.h"

#include <QGuiApplication>
#include <QLoggingCategory>
#include <QPalette>
#include <QStyleHints>

namespace {
Q_LOGGING_CATEGORY(lcTheme, "trestle.theme")
}

Theme::Theme(QObject* parent) : Theme(OmarchyThemeWatcher::defaultDirectory(), Desktop::Detect, parent) {}

Theme::Theme(const QString& omarchyDirectory, Desktop desktop, QObject* parent) : QObject(parent), m_omarchy(omarchyDirectory) {
    if (desktop == Desktop::Detect) {
        m_portal = std::make_unique<PortalAppearance>();
        m_rounding = std::make_unique<HyprlandRounding>();
        connect(m_portal.get(), &PortalAppearance::changed, this, &Theme::update);
        connect(m_rounding.get(), &HyprlandRounding::changed, this, &Theme::changed);
    }
    connect(&m_omarchy, &OmarchyThemeWatcher::changed, this, &Theme::update);
    connect(QGuiApplication::styleHints(), &QStyleHints::colorSchemeChanged, this, &Theme::update);
    update();
}

QVariantMap Theme::roles() const {
    return {
        {QStringLiteral("content"), content()},
        {QStringLiteral("text"), text()},
        {QStringLiteral("secondaryText"), secondaryText()},
        {QStringLiteral("tertiaryText"), tertiaryText()},
        {QStringLiteral("separator"), separator()},
        {QStringLiteral("selection"), selection()},
        {QStringLiteral("fill"), fill()},
        {QStringLiteral("accent"), accent()},
        {QStringLiteral("red"), red()},
        {QStringLiteral("green"), green()},
        {QStringLiteral("yellow"), yellow()},
        {QStringLiteral("orange"), orange()},
        {QStringLiteral("blue"), blue()},
        {QStringLiteral("purple"), purple()},
        {QStringLiteral("window"), window()},
    };
}

void Theme::update() {
    ThemePalette palette;
    if (const auto& colors = m_omarchy.colors()) {
        palette = ThemePalette::fromOmarchyColors(*colors);
        if (m_rounding) {
            // A theme switch can bring its own rounding.
            m_rounding->refresh();
        }
    } else {
        const std::optional<bool> portalDark = m_portal ? m_portal->prefersDark() : std::nullopt;
        palette = ThemePalette::neutral(portalDark.value_or(QGuiApplication::styleHints()->colorScheme() == Qt::ColorScheme::Dark));
        if (const std::optional<QColor> accent = m_portal ? m_portal->accent() : std::nullopt) {
            palette.accent = *accent;
        }
    }
    if (palette == m_palette) {
        return;
    }
    m_palette = palette;
    qCInfo(lcTheme) << "Theme changed to" << (palette.dark ? "dark" : "light") << (m_omarchy.colors() ? "from Omarchy" : "");
    applyToApplication();
    emit changed();
}

// Controls draw with the application's palette, so they follow the theme without each
// view binding its colors.
void Theme::applyToApplication() const {
    QPalette palette(m_palette.fill, m_palette.window);
    palette.setColor(QPalette::Window, m_palette.window);
    palette.setColor(QPalette::WindowText, m_palette.text);
    palette.setColor(QPalette::Base, m_palette.content);
    palette.setColor(QPalette::AlternateBase, m_palette.fill);
    palette.setColor(QPalette::Text, m_palette.text);
    palette.setColor(QPalette::Button, m_palette.fill);
    palette.setColor(QPalette::ButtonText, m_palette.text);
    palette.setColor(QPalette::Highlight, m_palette.accent);
    palette.setColor(QPalette::HighlightedText, m_palette.accentText());
    palette.setColor(QPalette::Accent, m_palette.accent);
    palette.setColor(QPalette::Link, m_palette.accent);
    palette.setColor(QPalette::PlaceholderText, m_palette.tertiaryText);
    palette.setColor(QPalette::ToolTipBase, m_palette.content);
    palette.setColor(QPalette::ToolTipText, m_palette.text);
    for (const auto role : {QPalette::WindowText, QPalette::Text, QPalette::ButtonText}) {
        palette.setColor(QPalette::Disabled, role, m_palette.tertiaryText);
    }
    QGuiApplication::setPalette(palette);
}
