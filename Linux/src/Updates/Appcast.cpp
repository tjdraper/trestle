#include "Updates/Appcast.h"

#include <QRegularExpression>
#include <QXmlStreamReader>

#include <algorithm>

namespace {

const QString sparkleNamespace = QStringLiteral("http://www.andymatuschak.org/xml-namespaces/sparkle");

} // namespace

QList<Appcast::Item> Appcast::parse(const QByteArray& xml, const QString& architecture) {
    const QString platform = QStringLiteral("linux-") + architecture;
    QList<Item> items;
    QXmlStreamReader reader(xml);
    Item item;
    bool inItem = false;
    bool hasEnclosure = false;
    while (!reader.atEnd()) {
        reader.readNext();
        if (reader.isStartElement()) {
            const auto name = reader.name();
            if (name == u"item") {
                item = Item();
                inItem = true;
                hasEnclosure = false;
            } else if (!inItem) {
                continue;
            } else if (name == u"enclosure" && reader.namespaceUri().isEmpty()) {
                const QXmlStreamAttributes attributes = reader.attributes();
                if (attributes.value(sparkleNamespace, u"os") == platform) {
                    item.download = QUrl(attributes.value(u"url").toString());
                    item.length = attributes.value(u"length").toLongLong();
                    item.signature = attributes.value(sparkleNamespace, u"edSignature").toString();
                    hasEnclosure = true;
                }
            } else if (reader.namespaceUri() == sparkleNamespace && name == u"version") {
                item.version = reader.readElementText().trimmed();
            } else if (name == u"description" && reader.namespaceUri().isEmpty()) {
                item.notes = reader.readElementText().trimmed();
            }
        } else if (reader.isEndElement() && reader.name() == u"item") {
            inItem = false;
            if (hasEnclosure && !item.version.isEmpty() && item.download.isValid() && !item.signature.isEmpty()) {
                items.append(item);
            }
        }
    }
    if (reader.hasError()) {
        return {};
    }
    return items;
}

int Appcast::compareVersions(const QString& left, const QString& right) {
    const QStringList leftParts = left.split(QLatin1Char('.'));
    const QStringList rightParts = right.split(QLatin1Char('.'));
    const qsizetype shared = std::min(leftParts.size(), rightParts.size());
    for (qsizetype index = 0; index < shared; ++index) {
        const qlonglong leftNumber = leftParts.at(index).toLongLong();
        const qlonglong rightNumber = rightParts.at(index).toLongLong();
        if (leftNumber != rightNumber) {
            return leftNumber < rightNumber ? -1 : 1;
        }
    }
    if (leftParts.size() == rightParts.size()) {
        return 0;
    }
    return leftParts.size() < rightParts.size() ? -1 : 1;
}

bool Appcast::isNewerRelease(const QString& version, const QString& than) {
    static const QRegularExpression release(QStringLiteral(R"(^\d{4}\.\d+(\.\d+)?$)"));
    return release.match(version).hasMatch() && release.match(than).hasMatch() && compareVersions(version, than) > 0;
}

std::optional<Appcast::Item> Appcast::newest(const QList<Item>& items, const QString& currentVersion) {
    std::optional<Item> newest;
    for (const Item& item : items) {
        if (compareVersions(item.version, currentVersion) > 0 && (!newest || compareVersions(item.version, newest->version) > 0)) {
            newest = item;
        }
    }
    return newest;
}

QString Appcast::thisArchitecture() {
#if defined(__aarch64__)
    return QStringLiteral("aarch64");
#else
    return QStringLiteral("x86_64");
#endif
}
