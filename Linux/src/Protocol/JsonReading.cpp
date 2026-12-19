#include "Protocol/JsonReading.h"

#include <QJsonArray>

namespace {
constexpr qsizetype sha256Size = 32;
}

namespace JsonReading {

QDateTime time(const QJsonValue& value) {
    return QDateTime::fromString(value.toString(), Qt::ISODateWithMs);
}

QStringList strings(const QJsonValue& value) {
    QStringList read;
    for (const auto& item : value.toArray()) {
        if (item.isString()) {
            read.append(item.toString());
        }
    }
    return read;
}

QByteArray keyHash(const QJsonValue& value) {
    const auto decoded = QByteArray::fromBase64Encoding(value.toString().toLatin1(), QByteArray::AbortOnBase64DecodingErrors);
    return decoded && (*decoded).size() == sha256Size ? *decoded : QByteArray();
}

} // namespace JsonReading
