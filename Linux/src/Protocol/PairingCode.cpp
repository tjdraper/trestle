#include "Protocol/PairingCode.h"

#include "Protocol/JsonReading.h"

#include <QJsonDocument>
#include <QJsonObject>

namespace {
const QString prefix = QStringLiteral("trestle-pair-1.");
}

std::optional<PairingCode> PairingCode::read(const QString& text) {
    // A code copied from a terminal can have line breaks where it wrapped.
    const QString trimmed = text.simplified().remove(u' ');
    if (!trimmed.startsWith(prefix)) {
        return std::nullopt;
    }
    const auto decoded = QByteArray::fromBase64Encoding(trimmed.sliced(prefix.size()).toLatin1(),
                                                        QByteArray::Base64UrlEncoding | QByteArray::OmitTrailingEquals |
                                                            QByteArray::AbortOnBase64DecodingErrors);
    if (!decoded) {
        return std::nullopt;
    }
    const QJsonObject body = QJsonDocument::fromJson(*decoded).object();
    PairingCode code{
        .name = body.value(u"name").toString(),
        .addresses = JsonReading::strings(body.value(u"addresses")),
        .pin = JsonReading::keyHash(body.value(u"keyHash")),
        .token = body.value(u"token").toString(),
        .expiresAt = JsonReading::time(body.value(u"expiresAt")),
    };
    if (code.token.isEmpty() || code.addresses.isEmpty() || code.pin.isEmpty() || !code.expiresAt.isValid()) {
        return std::nullopt;
    }
    return code;
}
