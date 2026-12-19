#pragma once

#include <QByteArray>

// Whether `signature`, in DER form, is the X9.63 public key's ECDSA signature over SHA-256 of
// `message`, as a runner checks it.
[[nodiscard]] bool isSignedBy(const QByteArray& publicKey, const QByteArray& message, const QByteArray& signature);
