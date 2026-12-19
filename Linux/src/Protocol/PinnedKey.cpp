#include "Protocol/PinnedKey.h"

#include <QCryptographicHash>
#include <QSslKey>
#include <QSslSocket>

namespace {

// A P-256 public key's DER (RFC 5480) is always these bytes and then its X9.63 form.
const QByteArray p256Prefix = QByteArray::fromHex("3059301306072a8648ce3d020106082a8648ce3d030107034200");
constexpr qsizetype p256PointSize = 65;

} // namespace

namespace PinnedKey {

std::optional<QByteArray> keyHash(const QSslCertificate& certificate) {
    const QByteArray der = certificate.publicKey().toDer();
    if (der.size() != p256Prefix.size() + p256PointSize || !der.startsWith(p256Prefix)) {
        return std::nullopt;
    }
    return QCryptographicHash::hash(der.last(p256PointSize), QCryptographicHash::Sha256);
}

bool matches(const QSslCertificate& certificate, const QByteArray& pin) {
    const std::optional<QByteArray> hash = keyHash(certificate);
    return hash && *hash == pin;
}

QSslConfiguration tlsConfiguration() {
    QSslConfiguration configuration = QSslConfiguration::defaultConfiguration();
    configuration.setProtocol(QSsl::TlsV1_3OrLater);
    // Qt's own checks are of a chain to a certificate authority, which a runner's has none of.
    configuration.setPeerVerifyMode(QSslSocket::VerifyNone);
    configuration.setCaCertificates({});
    return configuration;
}

} // namespace PinnedKey
