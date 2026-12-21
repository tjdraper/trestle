#include "Updates/UpdateSignature.h"

#include <QByteArray>
#include <QFile>

#include <memory>
#include <openssl/evp.h>

namespace {

constexpr qsizetype keySize = 32;
constexpr qsizetype signatureSize = 64;

} // namespace

QString UpdateSignature::publicKey() {
    return QStringLiteral(TRESTLE_UPDATES_KEY);
}

bool UpdateSignature::isValid(QByteArrayView contents, const QString& signature, const QString& publicKey) {
    const auto signatureBytes = QByteArray::fromBase64Encoding(signature.toLatin1(), QByteArray::AbortOnBase64DecodingErrors);
    const auto keyBytes = QByteArray::fromBase64Encoding(publicKey.toLatin1(), QByteArray::AbortOnBase64DecodingErrors);
    if (!signatureBytes || !keyBytes || signatureBytes.decoded.size() != signatureSize || keyBytes.decoded.size() != keySize) {
        return false;
    }
    const std::unique_ptr<EVP_PKEY, decltype(&EVP_PKEY_free)> key(
        EVP_PKEY_new_raw_public_key(EVP_PKEY_ED25519, nullptr, reinterpret_cast<const unsigned char*>(keyBytes.decoded.constData()),
                                    keySize),
        EVP_PKEY_free);
    const std::unique_ptr<EVP_MD_CTX, decltype(&EVP_MD_CTX_free)> context(EVP_MD_CTX_new(), EVP_MD_CTX_free);
    if (!key || !context || EVP_DigestVerifyInit(context.get(), nullptr, nullptr, nullptr, key.get()) != 1) {
        return false;
    }
    // Ed25519 signs the message whole, with no digest first, so it's checked in one call.
    return EVP_DigestVerify(context.get(), reinterpret_cast<const unsigned char*>(signatureBytes.decoded.constData()), signatureSize,
                            reinterpret_cast<const unsigned char*>(contents.data()), static_cast<size_t>(contents.size())) == 1;
}

bool UpdateSignature::fileIsValid(const QString& path, const QString& signature, const QString& publicKey) {
    QFile file(path);
    if (!file.open(QIODevice::ReadOnly)) {
        return false;
    }
    if (file.size() == 0) {
        return isValid({}, signature, publicKey);
    }
    const uchar* mapped = file.map(0, file.size());
    if (mapped == nullptr) {
        return false;
    }
    return isValid(QByteArrayView(mapped, file.size()), signature, publicKey);
}
