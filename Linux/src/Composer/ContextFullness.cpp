#include "Composer/ContextFullness.h"

#include <QCoreApplication>
#include <QLocale>

#include <algorithm>
#include <cmath>

namespace {

// Such as 980, 52K, or 1.2M.
QString compact(qint64 tokens) {
    const auto shortened = [](double value, const QString& unit) {
        QString number = QLocale().toString(value, 'f', 1);
        if (std::fmod(std::round(value * 10), 10) == 0) {
            number = QLocale().toString(value, 'f', 0);
        }
        return number + unit;
    };
    constexpr double thousand = 1e3;
    constexpr double million = 1e6;
    const auto count = static_cast<double>(tokens);
    if (count >= million) {
        return shortened(count / million, QStringLiteral("M"));
    }
    return count >= thousand ? shortened(count / thousand, QStringLiteral("K")) : QLocale().toString(tokens);
}

} // namespace

ContextFullness::ContextFullness(const ContextUsage& usage, bool showsCost)
    : isKnown(true), fraction(usage.size > 0 ? std::min(static_cast<double>(usage.used) / static_cast<double>(usage.size), 1.0) : 0) {
    amount = compact(usage.used) + QStringLiteral(" / ") + compact(usage.size) + QStringLiteral(" · ") + percent();
    if (showsCost && usage.cost) {
        const QString sum = usage.cost->currency == u"USD" ? QStringLiteral("$%1").arg(QLocale().toString(usage.cost->amount, 'f', 2))
                                                           : QLocale().toCurrencyString(usage.cost->amount, usage.cost->currency + u' ');
        cost = QCoreApplication::translate("ContextFullness", "Cost so far: %1").arg(sum);
    }
}

QString ContextFullness::percent() const {
    constexpr int whole = 100;
    return QStringLiteral("%1%").arg(std::lround(fraction * whole));
}
