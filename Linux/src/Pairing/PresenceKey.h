#pragma once

#include "Protocol/DeviceKey.h"

#include <QByteArray>
#include <QString>

#include <optional>

// The key that proves a person is here, for opening a pairing window on another computer's runner
// (spec §5). Nothing on Linux asks a person before a key signs, as the Secure Enclave does, so it's
// kept encrypted with the account password, and a program that reads the keyring can't sign with it.
// Both take a good part of a second, so guessing is slow, and are run off the main thread.
namespace PresenceKey {

// Empty when OpenSSL fails.
[[nodiscard]] QByteArray seal(const DeviceKey& key, const QString& password);
// None for another password than it was sealed with.
[[nodiscard]] std::optional<DeviceKey> unseal(const QByteArray& sealed, const QString& password);

} // namespace PresenceKey
