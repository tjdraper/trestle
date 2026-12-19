#include "Theme/ThemePalette.h"

#include <QHash>
#include <QRegularExpression>

#include <cmath>

QColor ThemePalette::accentText() const {
    // WCAG relative luminance, with the threshold where black and white contrast equally.
    auto linear = [](double value) { return value <= 0.04045 ? value / 12.92 : std::pow((value + 0.055) / 1.055, 2.4); };
    const double luminance = (0.2126 * linear(accent.redF())) + (0.7152 * linear(accent.greenF())) + (0.0722 * linear(accent.blueF()));
    return luminance > 0.179 ? QColor(Qt::black) : QColor(Qt::white);
}

ThemePalette ThemePalette::neutral(bool dark) {
    if (dark) {
        return {.dark = true,
                .window = QColor(0x24, 0x24, 0x26),
                .content = QColor(0x1b, 0x1b, 0x1d),
                .text = QColor(0xe6, 0xe6, 0xe8),
                .secondaryText = QColor(0xa8, 0xa8, 0xad),
                .tertiaryText = QColor(0x74, 0x74, 0x7a),
                .separator = QColor(0x3a, 0x3a, 0x3e),
                .selection = QColor(0x3a, 0x3a, 0x3e),
                .fill = QColor(0x2e, 0x2e, 0x31),
                .accent = QColor(0x5b, 0x9b, 0xe6),
                .red = QColor(0xf0, 0x6a, 0x6a),
                .green = QColor(0x5f, 0xc8, 0x7a),
                .yellow = QColor(0xe8, 0xc4, 0x4a),
                .orange = QColor(0xf0, 0x9a, 0x4a),
                .blue = QColor(0x5b, 0x9b, 0xe6),
                .purple = QColor(0xb4, 0x8a, 0xe6)};
    }
    return {.dark = false,
            .window = QColor(0xf0, 0xf0, 0xf2),
            .content = QColor(0xff, 0xff, 0xff),
            .text = QColor(0x1d, 0x1d, 0x1f),
            .secondaryText = QColor(0x5e, 0x5e, 0x63),
            .tertiaryText = QColor(0x8e, 0x8e, 0x93),
            .separator = QColor(0xd8, 0xd8, 0xdc),
            .selection = QColor(0xdc, 0xdc, 0xe0),
            .fill = QColor(0xe8, 0xe8, 0xeb),
            .accent = QColor(0x1f, 0x6f, 0xd1),
            .red = QColor(0xc4, 0x2b, 0x2b),
            .green = QColor(0x1e, 0x8a, 0x3e),
            .yellow = QColor(0xa6, 0x7c, 0x00),
            .orange = QColor(0xc8, 0x5a, 0x0a),
            .blue = QColor(0x1f, 0x6f, 0xd1),
            .purple = QColor(0x7d, 0x4b, 0xc4)};
}

ThemePalette ThemePalette::fromOmarchyColors(const QString& toml) {
    static const QRegularExpression line(QStringLiteral(R"(^\s*([A-Za-z_]+)\s*=\s*["']([^"']*)["'])"), QRegularExpression::MultilineOption);
    QHash<QString, QString> values;
    for (auto match = line.globalMatch(toml); match.hasNext();) {
        const auto found = match.next();
        values.insert(found.captured(1), found.captured(2));
    }

    const QColor background = QColor::fromString(values.value(QStringLiteral("background")));
    const QString mode = values.value(QStringLiteral("mode"));
    const bool dark = mode.isEmpty() ? background.isValid() && background.lightnessF() < 0.5 : mode == QStringLiteral("dark");

    ThemePalette palette = neutral(dark);
    auto take = [&values](QColor& role, const char* key) {
        const QColor color = QColor::fromString(values.value(QLatin1String(key)));
        if (color.isValid()) {
            role = color;
        }
    };
    take(palette.window, "dark_background");
    take(palette.content, "background");
    take(palette.text, "foreground");
    take(palette.secondaryText, "light_foreground");
    take(palette.tertiaryText, "dark_foreground");
    take(palette.separator, "selection");
    take(palette.selection, "selection");
    take(palette.fill, "lighter_background");
    take(palette.accent, "accent");
    take(palette.red, "red");
    take(palette.green, "green");
    take(palette.yellow, "yellow");
    take(palette.orange, "orange");
    take(palette.blue, "blue");
    take(palette.purple, "magenta");
    return palette;
}
