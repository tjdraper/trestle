#include "Pairing/PresenceKey.h"

#include <array>
#include <memory>
#include <openssl/crypto.h>
#include <openssl/evp.h>
#include <openssl/rand.h>

namespace {

// Sealed as the salt, the nonce, AES-GCM's tag, then the encrypted key.
constexpr int saltSize = 16;
constexpr int nonceSize = 12;
constexpr int tagSize = 16;
constexpr int headerSize = saltSize + nonceSize + tagSize;

// 128 MiB for each guess, OWASP's first choice for scrypt. Changing these makes every key sealed
// before unreadable.
constexpr uint64_t scryptCost = 1U << 17U;
constexpr uint64_t scryptBlockSize = 8;
constexpr uint64_t scryptParallelism = 1;
constexpr uint64_t scryptMemoryLimit = 256ULL * 1024 * 1024;

using CipherContext = std::unique_ptr<EVP_CIPHER_CTX, decltype(&EVP_CIPHER_CTX_free)>;

const unsigned char* bytes(const QByteArray& data, qsizetype offset = 0) {
    return reinterpret_cast<const unsigned char*>(data.constData()) + offset;
}

unsigned char* bytes(QByteArray& data, qsizetype offset = 0) {
    return reinterpret_cast<unsigned char*>(data.data()) + offset;
}

// The encryption key a password and salt make, wiped once it's used.
class DerivedKey {
public:
    DerivedKey(const QString& password, const unsigned char* salt) {
        QByteArray text = password.toUtf8();
        m_isValid = EVP_PBE_scrypt(text.constData(), static_cast<size_t>(text.size()), salt, saltSize, scryptCost, scryptBlockSize,
                                   scryptParallelism, scryptMemoryLimit, m_key.data(), m_key.size()) == 1;
        OPENSSL_cleanse(text.data(), static_cast<size_t>(text.size()));
    }
    ~DerivedKey() { OPENSSL_cleanse(m_key.data(), m_key.size()); }
    Q_DISABLE_COPY_MOVE(DerivedKey)

    [[nodiscard]] bool isValid() const { return m_isValid; }
    [[nodiscard]] const unsigned char* data() const { return m_key.data(); }

private:
    std::array<unsigned char, 32> m_key{};
    bool m_isValid = false;
};

} // namespace

namespace PresenceKey {

QByteArray seal(const DeviceKey& key, const QString& password) {
    QByteArray plain = key.privateForm();
    QByteArray sealed(headerSize + plain.size(), Qt::Uninitialized);
    if (plain.isEmpty() || RAND_bytes(bytes(sealed), saltSize + nonceSize) != 1) {
        return {};
    }
    const DerivedKey derived(password, bytes(sealed));
    const CipherContext context(EVP_CIPHER_CTX_new(), &EVP_CIPHER_CTX_free);
    int size = 0;
    const bool isSealed =
        derived.isValid() && context &&
        EVP_EncryptInit_ex(context.get(), EVP_aes_256_gcm(), nullptr, derived.data(), bytes(sealed, saltSize)) == 1 &&
        EVP_EncryptUpdate(context.get(), bytes(sealed, headerSize), &size, bytes(plain), static_cast<int>(plain.size())) == 1 &&
        EVP_EncryptFinal_ex(context.get(), bytes(sealed, headerSize + size), &size) == 1 &&
        EVP_CIPHER_CTX_ctrl(context.get(), EVP_CTRL_GCM_GET_TAG, tagSize, bytes(sealed, saltSize + nonceSize)) == 1;
    OPENSSL_cleanse(plain.data(), static_cast<size_t>(plain.size()));
    return isSealed ? sealed : QByteArray();
}

std::optional<DeviceKey> unseal(const QByteArray& sealed, const QString& password) {
    if (sealed.size() <= headerSize) {
        return std::nullopt;
    }
    const DerivedKey derived(password, bytes(sealed));
    const CipherContext context(EVP_CIPHER_CTX_new(), &EVP_CIPHER_CTX_free);
    QByteArray tag = sealed.sliced(saltSize + nonceSize, tagSize);
    QByteArray plain(sealed.size() - headerSize, Qt::Uninitialized);
    int size = 0;
    const bool isUnsealed =
        derived.isValid() && context &&
        EVP_DecryptInit_ex(context.get(), EVP_aes_256_gcm(), nullptr, derived.data(), bytes(sealed, saltSize)) == 1 &&
        EVP_DecryptUpdate(context.get(), bytes(plain), &size, bytes(sealed, headerSize), static_cast<int>(plain.size())) == 1 &&
        EVP_CIPHER_CTX_ctrl(context.get(), EVP_CTRL_GCM_SET_TAG, tagSize, tag.data()) == 1 &&
        EVP_DecryptFinal_ex(context.get(), bytes(plain, size), &size) == 1;
    std::optional<DeviceKey> key = isUnsealed ? DeviceKey::read(plain) : std::nullopt;
    OPENSSL_cleanse(plain.data(), static_cast<size_t>(plain.size()));
    return key;
}

} // namespace PresenceKey
