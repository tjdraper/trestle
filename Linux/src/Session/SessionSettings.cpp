#include "Session/SessionSettings.h"

#include <QCollator>
#include <QFontInfo>
#include <QGuiApplication>

#include <algorithm>

namespace {

const QString widthKey = QStringLiteral("Sessions/width");
const QString textSizeKey = QStringLiteral("Sessions/textSize");
const QString wrapsCodeKey = QStringLiteral("Sessions/wrapsCode");
const QString showsFormattingKey = QStringLiteral("Sessions/showsFormatting");
const QString usesSmartPunctuationKey = QStringLiteral("Sessions/usesSmartPunctuation");
const QString trustedHostsKey = QStringLiteral("Sessions/trustedImageHosts");
const QString trustedRunnersKey = QStringLiteral("Sessions/trustedImageRunners");

} // namespace

SessionSettings::SessionSettings(QSettings& settings, QObject* parent) : QObject(parent), m_settings(settings) {}

void SessionSettings::set(const QString& key, const QVariant& value) {
    if (m_settings.value(key) != value) {
        m_settings.setValue(key, value);
        emit changed();
    }
}

QStringList SessionSettings::widths() {
    return {QStringLiteral("narrow"), QStringLiteral("medium"), QStringLiteral("wide"), QStringLiteral("full")};
}

QString SessionSettings::width() const {
    const QString kept = m_settings.value(widthKey).toString();
    return widths().contains(kept) ? kept : widths().constFirst();
}

void SessionSettings::setWidth(const QString& width) {
    if (widths().contains(width)) {
        set(widthKey, width);
    }
}

int SessionSettings::pixels(const QString& width) {
    if (width == u"narrow") {
        return 640;
    }
    if (width == u"medium") {
        return 860;
    }
    return width == u"wide" ? 1100 : 0;
}

// The desktop's own text size.
int SessionSettings::standardTextSize() {
    return std::clamp(QFontInfo(QGuiApplication::font()).pixelSize(), smallestTextSize(), biggestTextSize());
}

int SessionSettings::textSize() const {
    return std::clamp(m_settings.value(textSizeKey, standardTextSize()).toInt(), smallestTextSize(), biggestTextSize());
}

void SessionSettings::setTextSize(int size) {
    set(textSizeKey, std::clamp(size, smallestTextSize(), biggestTextSize()));
}

bool SessionSettings::wrapsCode() const {
    return m_settings.value(wrapsCodeKey, false).toBool();
}

void SessionSettings::setWrapsCode(bool wraps) {
    set(wrapsCodeKey, wraps);
}

bool SessionSettings::showsFormatting() const {
    return m_settings.value(showsFormattingKey, false).toBool();
}

void SessionSettings::setShowsFormatting(bool shows) {
    set(showsFormattingKey, shows);
}

bool SessionSettings::usesSmartPunctuation() const {
    return m_settings.value(usesSmartPunctuationKey, true).toBool();
}

void SessionSettings::setUsesSmartPunctuation(bool uses) {
    set(usesSmartPunctuationKey, uses);
}

QStringList SessionSettings::trustedHosts() const {
    return m_settings.value(trustedHostsKey).toStringList();
}

void SessionSettings::trustHost(const QString& host) {
    const QString trusted = host.toLower();
    QStringList hosts = trustedHosts();
    if (trusted.isEmpty() || hosts.contains(trusted)) {
        return;
    }
    hosts.append(trusted);
    hosts.sort();
    m_settings.setValue(trustedHostsKey, hosts);
    emit trustChanged();
}

void SessionSettings::forgetHost(const QString& host) {
    QStringList hosts = trustedHosts();
    hosts.removeAll(host);
    m_settings.setValue(trustedHostsKey, hosts);
    emit trustChanged();
}

QVariantList SessionSettings::trustedRunners() const {
    const QVariantMap kept = m_settings.value(trustedRunnersKey).toMap();
    QVariantList runners;
    for (auto runner = kept.begin(); runner != kept.end(); ++runner) {
        runners.append(QVariantMap{{QStringLiteral("id"), runner.key()}, {QStringLiteral("name"), runner.value()}});
    }
    const QCollator collator;
    std::ranges::sort(runners, [&collator](const QVariant& left, const QVariant& right) {
        const QString name = QStringLiteral("name");
        return collator.compare(left.toMap().value(name).toString(), right.toMap().value(name).toString()) < 0;
    });
    return runners;
}

bool SessionSettings::trustsRunner(const QString& runnerId) const {
    return m_settings.value(trustedRunnersKey).toMap().contains(runnerId);
}

void SessionSettings::trustRunner(const QString& runnerId, const QString& name) {
    QVariantMap runners = m_settings.value(trustedRunnersKey).toMap();
    runners.insert(runnerId, name);
    m_settings.setValue(trustedRunnersKey, runners);
    emit trustChanged();
}

void SessionSettings::forgetRunner(const QString& runnerId) {
    QVariantMap runners = m_settings.value(trustedRunnersKey).toMap();
    runners.remove(runnerId);
    m_settings.setValue(trustedRunnersKey, runners);
    emit trustChanged();
}
