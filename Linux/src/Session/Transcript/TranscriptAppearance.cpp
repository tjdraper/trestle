#include "Session/Transcript/TranscriptAppearance.h"

#include <QFontDatabase>
#include <QGuiApplication>

namespace {

QString css(const QColor& color) {
    return QStringLiteral("rgba(%1, %2, %3, %4)")
        .arg(QString::number(color.red()), QString::number(color.green()), QString::number(color.blue()),
             QString::number(color.alphaF(), 'f', 3));
}

// `amount` of `color` over `base`, as one opaque color.
QColor mix(const QColor& color, const QColor& base, double amount) {
    const auto channel = [amount](double over, double under) { return (over * amount) + (under * (1 - amount)); };
    return QColor::fromRgbF(static_cast<float>(channel(color.redF(), base.redF())),
                            static_cast<float>(channel(color.greenF(), base.greenF())),
                            static_cast<float>(channel(color.blueF(), base.blueF())));
}

QString quoted(QString family) {
    return u'"' + family.remove(u'"').remove(u'\\') + u'"';
}

} // namespace

namespace TranscriptAppearance {

QJsonObject message(bool dark, const QVariantMap& colors, const QString& width, const SessionSettings& settings) {
    const auto role = [&colors](const char* name) { return colors.value(QLatin1String(name)).value<QColor>(); };
    const QColor content = role("content");
    const QColor text = role("text");
    const int pixels = SessionSettings::pixels(width);
    QJsonObject properties{
        {QStringLiteral("--font-body"), QString(quoted(QGuiApplication::font().family()) + QStringLiteral(", sans-serif"))},
        {QStringLiteral("--font-mono"),
         QString(quoted(QFontDatabase::systemFont(QFontDatabase::FixedFont).family()) + QStringLiteral(", monospace"))},
        {QStringLiteral("--content-width"), pixels == 0 ? QStringLiteral("none") : QStringLiteral("%1px").arg(pixels)},
        // Chromium draws its own scroll bar, whose track stays white in a theme that isn't.
        {QStringLiteral("--scrollbar"), QString(css(mix(text, content, 0.3)) + u' ' + css(content))},
        {QStringLiteral("--font-size"), QStringLiteral("%1px").arg(settings.textSize())},
    };
    const QList<std::pair<const char*, QColor>> values{
        {"--text", text},
        {"--text-secondary", role("secondaryText")},
        {"--background", content},
        {"--surface", mix(text, content, 0.05)},
        {"--surface-strong", mix(text, content, 0.1)},
        {"--separator", role("separator")},
        {"--accent", role("accent")},
        {"--selection", mix(role("accent"), content, 0.35)},
        {"--user-bubble", mix(role("accent"), content, 0.14)},
        {"--added", mix(role("green"), content, 0.15)},
        {"--added-text", role("green")},
        {"--removed", mix(role("red"), content, 0.15)},
        {"--removed-text", role("red")},
        {"--warning", role("orange")},
        {"--error", role("red")},
        {"--status-working", role("blue")},
        {"--status-needs-you", role("orange")},
        {"--hl-keyword", role("purple")},
        {"--hl-string", role("green")},
        {"--hl-number", role("orange")},
        {"--hl-comment", role("secondaryText")},
        {"--hl-type", role("yellow")},
        {"--hl-function", role("blue")},
        {"--hl-meta", role("red")},
    };
    for (const auto& [name, color] : values) {
        properties.insert(QLatin1String(name), css(color));
    }
    return {{QStringLiteral("type"), QStringLiteral("appearance")},
            {QStringLiteral("colorScheme"), dark ? QStringLiteral("dark") : QStringLiteral("light")},
            {QStringLiteral("properties"), properties},
            {QStringLiteral("wrapsCode"), settings.wrapsCode()}};
}

} // namespace TranscriptAppearance
