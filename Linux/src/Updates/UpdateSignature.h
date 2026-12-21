#pragma once

#include <QByteArrayView>
#include <QString>

// The Ed25519 signature Sparkle's sign_update makes over a whole file, checked against the Mac
// app's update key, so one key signs both apps' updates.
namespace UpdateSignature {

// The key this build trusts, from the release's config, or empty in a build that never updates.
[[nodiscard]] QString publicKey();

// Both base64, as sign_update prints them and the feed carries them.
[[nodiscard]] bool isValid(QByteArrayView contents, const QString& signature, const QString& publicKey);

// Reads the file through a memory map, since an AppImage is hundreds of megabytes.
[[nodiscard]] bool fileIsValid(const QString& path, const QString& signature, const QString& publicKey);

} // namespace UpdateSignature
