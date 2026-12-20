#include "Protocol/SessionLink.h"

#include <QStringList>
#include <QUrl>

namespace {
constexpr qsizetype sha256Size = 32;
// A hash's length in base64url without padding.
constexpr qsizetype encodedHashSize = 43;
} // namespace

QString SessionLink::text(const QByteArray& pin, const QString& sessionId) {
    if (pin.size() != sha256Size || sessionId.isEmpty()) {
        return {};
    }
    const QByteArray key = pin.toBase64(QByteArray::Base64UrlEncoding | QByteArray::OmitTrailingEquals);
    // Leaves what Go's url.PathEscape leaves, so the CLI and the apps make the same link.
    const QByteArray session = QUrl::toPercentEncoding(sessionId, "$&+:=@");
    return QStringLiteral("trestle://session/%1/%2").arg(QString::fromLatin1(key), QString::fromLatin1(session));
}

std::optional<SessionLink> SessionLink::read(const QString& link) {
    const QUrl url(link, QUrl::StrictMode);
    if (!url.isValid() || url.scheme() != u"trestle" || url.host() != u"session" || !url.userInfo().isEmpty() || url.port() != -1) {
        return std::nullopt;
    }
    const QStringList parts = url.path(QUrl::FullyEncoded).split(u'/');
    if (parts.size() != 3 || !parts.at(0).isEmpty() || parts.at(1).size() != encodedHashSize) {
        return std::nullopt;
    }
    const auto pin =
        QByteArray::fromBase64Encoding(parts.at(1).toLatin1(), QByteArray::Base64UrlEncoding | QByteArray::AbortOnBase64DecodingErrors);
    const QString sessionId = QUrl::fromPercentEncoding(parts.at(2).toLatin1());
    if (!pin || (*pin).size() != sha256Size || sessionId.isEmpty()) {
        return std::nullopt;
    }
    return SessionLink{.pin = *pin, .sessionId = sessionId};
}
