#include "Protocol/DeviceKey.h"

#include <QString>

#include <openssl/evp.h>
#include <openssl/x509.h>

namespace {
constexpr int p256PointSize = 65;
}

DeviceKey::DeviceKey(EVP_PKEY* key) : m_key(key, &EVP_PKEY_free) {}

std::optional<DeviceKey> DeviceKey::generate() {
    EVP_PKEY* key = EVP_EC_gen("P-256");
    if (key == nullptr) {
        return std::nullopt;
    }
    return DeviceKey(key);
}

std::optional<DeviceKey> DeviceKey::read(const QByteArray& privateForm) {
    const auto* bytes = reinterpret_cast<const unsigned char*>(privateForm.constData());
    EVP_PKEY* key = d2i_AutoPrivateKey(nullptr, &bytes, static_cast<long>(privateForm.size()));
    if (key == nullptr) {
        return std::nullopt;
    }
    DeviceKey read(key);
    if (read.publicKey().size() != p256PointSize) {
        return std::nullopt;
    }
    return read;
}

QByteArray DeviceKey::publicKey() const {
    unsigned char* encoded = nullptr;
    const size_t size = EVP_PKEY_get1_encoded_public_key(m_key.get(), &encoded);
    QByteArray key(reinterpret_cast<const char*>(encoded), static_cast<qsizetype>(size));
    OPENSSL_free(encoded);
    return key;
}

QByteArray DeviceKey::sign(const QByteArray& message) const {
    const std::unique_ptr<EVP_MD_CTX, decltype(&EVP_MD_CTX_free)> context(EVP_MD_CTX_new(), &EVP_MD_CTX_free);
    const auto* bytes = reinterpret_cast<const unsigned char*>(message.constData());
    const auto length = static_cast<size_t>(message.size());
    size_t size = 0;
    if (!context || EVP_DigestSignInit(context.get(), nullptr, EVP_sha256(), nullptr, m_key.get()) != 1 ||
        EVP_DigestSign(context.get(), nullptr, &size, bytes, length) != 1) {
        return {};
    }
    QByteArray signature(static_cast<qsizetype>(size), Qt::Uninitialized);
    if (EVP_DigestSign(context.get(), reinterpret_cast<unsigned char*>(signature.data()), &size, bytes, length) != 1) {
        return {};
    }
    signature.truncate(static_cast<qsizetype>(size));
    return signature;
}

QByteArray DeviceKey::privateForm() const {
    const std::unique_ptr<PKCS8_PRIV_KEY_INFO, decltype(&PKCS8_PRIV_KEY_INFO_free)> info(EVP_PKEY2PKCS8(m_key.get()),
                                                                                         &PKCS8_PRIV_KEY_INFO_free);
    if (!info) {
        return {};
    }
    QByteArray encoded(i2d_PKCS8_PRIV_KEY_INFO(info.get(), nullptr), Qt::Uninitialized);
    auto* out = reinterpret_cast<unsigned char*>(encoded.data());
    i2d_PKCS8_PRIV_KEY_INFO(info.get(), &out);
    return encoded;
}

QByteArray signInStatement(const QByteArray& pin, const QString& deviceId, const QString& nonce) {
    return "trestle-sign-in-v1\n" + pin.toBase64() + '\n' + deviceId.toUtf8() + '\n' + nonce.toUtf8();
}

QByteArray presenceStatement(const QByteArray& pin, const QString& deviceId, const QString& nonce, const QString& method) {
    return "trestle-presence-v1\n" + pin.toBase64() + '\n' + deviceId.toUtf8() + '\n' + nonce.toUtf8() + '\n' + method.toUtf8();
}
