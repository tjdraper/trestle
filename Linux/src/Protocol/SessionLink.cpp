#include "Protocol/SessionLink.h"

#include <QUrl>

namespace {
constexpr qsizetype sha256Size = 32;
}

namespace SessionLink {

QString text(const QByteArray& pin, const QString& sessionId) {
    if (pin.size() != sha256Size || sessionId.isEmpty()) {
        return {};
    }
    const QByteArray key = pin.toBase64(QByteArray::Base64UrlEncoding | QByteArray::OmitTrailingEquals);
    // Leaves what Go's url.PathEscape leaves, so the CLI and the apps make the same link.
    const QByteArray session = QUrl::toPercentEncoding(sessionId, "$&+:=@");
    return QStringLiteral("trestle://session/%1/%2").arg(QString::fromLatin1(key), QString::fromLatin1(session));
}

} // namespace SessionLink
