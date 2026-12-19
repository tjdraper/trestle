#pragma once

#include <QByteArray>
#include <QSslCertificate>
#include <QSslConfiguration>

#include <optional>

// Checking a runner's TLS certificate against the key hash a device got when it paired (spec §4).
// The certificate is self-signed, so its chain, name, and dates are ignored: only its key counts.
namespace PinnedKey {

// SHA-256 of the certificate's public key in X9.63 form, as runners pin it, or none for a key that
// isn't P-256.
[[nodiscard]] std::optional<QByteArray> keyHash(const QSslCertificate& certificate);

[[nodiscard]] bool matches(const QSslCertificate& certificate, const QByteArray& pin);

// TLS 1.3 only. It accepts any certificate, so whoever uses it has to check `matches` before sending
// anything.
[[nodiscard]] QSslConfiguration tlsConfiguration();

} // namespace PinnedKey
