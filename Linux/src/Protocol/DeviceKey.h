#pragma once

#include <QByteArray>

#include <memory>
#include <optional>

using EVP_PKEY = struct evp_pkey_st;

// A P-256 key this device signs in to one runner with.
class DeviceKey {
public:
    // None when OpenSSL can't make one.
    [[nodiscard]] static std::optional<DeviceKey> generate();
    // From the form `privateForm` gives.
    [[nodiscard]] static std::optional<DeviceKey> read(const QByteArray& privateForm);

    // The public key in X9.63 uncompressed form.
    [[nodiscard]] QByteArray publicKey() const;
    // An ECDSA signature over SHA-256 of `message`, in DER form, or empty when OpenSSL fails.
    [[nodiscard]] QByteArray sign(const QByteArray& message) const;
    // PKCS #8, kept only in the keyring.
    [[nodiscard]] QByteArray privateForm() const;

private:
    explicit DeviceKey(EVP_PKEY* key);

    std::shared_ptr<EVP_PKEY> m_key;
};

// The bytes a device signs to sign in (spec §4).
[[nodiscard]] QByteArray signInStatement(const QByteArray& pin, const QString& deviceId, const QString& nonce);
// The bytes it signs to prove a person is there as it asks for `method` (spec §5).
[[nodiscard]] QByteArray presenceStatement(const QByteArray& pin, const QString& deviceId, const QString& nonce, const QString& method);
